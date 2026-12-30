package whatsapp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	maxLabels    = 50
	maxLabelName = 30
	maxChatName  = 100
)

// LabelColors are the colors a label can have. The dashboard decides how they look.
var LabelColors = []string{"blue", "teal", "green", "yellow", "orange", "pink", "purple", "gray"}

var ErrLabelNotFound = errors.New("label not found")

// InvalidLabel explains why a label or chat name was refused.
type InvalidLabel string

func (e InvalidLabel) Error() string { return string(e) }

// Label sorts chats, such as "Paid". Labels exist in Relix only and are shared by all numbers.
type Label struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// ChatInfo is what the user added to a chat.
type ChatInfo struct {
	Name   string  `json:"custom_name"` // "" = the name from WhatsApp
	Labels []Label `json:"labels"`
}

func (m *Manager) initLabels(ctx context.Context) error {
	for _, query := range []string{
		`CREATE TABLE IF NOT EXISTS relix_labels (id TEXT PRIMARY KEY, name TEXT NOT NULL, color TEXT NOT NULL)`,
		// The vault encrypts name; labels is a JSON list of label IDs, which may include deleted ones.
		`CREATE TABLE IF NOT EXISTS relix_chat_info (
			device_id TEXT NOT NULL,
			chat      TEXT NOT NULL,
			name      TEXT NOT NULL,
			labels    TEXT NOT NULL,
			PRIMARY KEY (device_id, chat)
		)`,
	} {
		if _, err := m.db.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	return nil
}

// Labels lists all labels by name.
func (m *Manager) Labels(ctx context.Context) ([]Label, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id, name, color FROM relix_labels`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	labels := []Label{}
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.ID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		labels = append(labels, l)
	}
	slices.SortFunc(labels, func(a, b Label) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return labels, rows.Err()
}

func cleanName(name string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(name, "\x00", "")), " ")
}

// SaveLabel changes the label with this ID, or creates one when the ID is empty.
func (m *Manager) SaveLabel(ctx context.Context, l Label) (Label, error) {
	l.Name = cleanName(l.Name)
	if n := utf8.RuneCountInString(l.Name); n == 0 || n > maxLabelName {
		return l, InvalidLabel("a label name needs 1 to 30 characters")
	}
	if !slices.Contains(LabelColors, l.Color) {
		return l, InvalidLabel("color must be one of: " + strings.Join(LabelColors, ", "))
	}
	m.labelMu.Lock()
	defer m.labelMu.Unlock()
	labels, err := m.Labels(ctx)
	if err != nil {
		return l, err
	}
	if slices.ContainsFunc(labels, func(o Label) bool { return o.ID != l.ID && strings.EqualFold(o.Name, l.Name) }) {
		return l, InvalidLabel("there is already a label with this name")
	}
	if l.ID == "" {
		if len(labels) >= maxLabels {
			return l, InvalidLabel("there can be at most 50 labels")
		}
		l.ID = uuid.New().String()
	} else if !slices.ContainsFunc(labels, func(o Label) bool { return o.ID == l.ID }) {
		return l, ErrLabelNotFound
	}
	if _, err := m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_labels (id, name, color) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, color = excluded.color`), l.ID, l.Name, l.Color); err != nil {
		return l, err
	}
	m.announce("chats", "", nil)
	return l, nil
}

// DeleteLabel removes a label, also from the chats that have it.
func (m *Manager) DeleteLabel(ctx context.Context, id string) error {
	res, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_labels WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return cmp.Or(err, ErrLabelNotFound)
	}
	m.announce("chats", "", nil)
	return nil
}

// chatInfos returns what was added to the chats of a number, by chat.
func (m *Manager) chatInfos(ctx context.Context, deviceID string) (map[string]ChatInfo, error) {
	labels, err := m.Labels(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := m.db.QueryContext(ctx, m.rewrite(`SELECT chat, name, labels FROM relix_chat_info WHERE device_id = ?`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	infos := map[string]ChatInfo{}
	for rows.Next() {
		var chat, name, data string
		var ids []string
		if err := rows.Scan(&chat, &name, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &ids); err != nil {
			return nil, err
		}
		if name, err = m.vault.open(name, deviceID, chat, "name"); err != nil {
			return nil, err
		}
		info := ChatInfo{Name: name, Labels: []Label{}}
		for _, l := range labels {
			if slices.Contains(ids, l.ID) {
				info.Labels = append(info.Labels, l)
			}
		}
		infos[chat] = info
	}
	return infos, rows.Err()
}

// UpdateChat changes the name or the labels of a chat; nil leaves them as they are.
func (m *Manager) UpdateChat(ctx context.Context, deviceID, chat string, name *string, labelIDs []string) (ChatInfo, error) {
	chat = parseJID(chat).String()
	m.labelMu.Lock()
	defer m.labelMu.Unlock()
	infos, err := m.chatInfos(ctx, deviceID)
	if err != nil {
		return ChatInfo{}, err
	}
	info := infos[chat]
	if name != nil {
		info.Name = cleanName(*name)
		if utf8.RuneCountInString(info.Name) > maxChatName {
			return info, InvalidLabel("a chat name can have at most 100 characters")
		}
	}
	if labelIDs != nil {
		labels, err := m.Labels(ctx)
		if err != nil {
			return info, err
		}
		for _, id := range labelIDs {
			if !slices.ContainsFunc(labels, func(l Label) bool { return l.ID == id }) {
				return info, ErrLabelNotFound
			}
		}
		info.Labels = slices.DeleteFunc(labels, func(l Label) bool { return !slices.Contains(labelIDs, l.ID) })
	}
	if info.Labels == nil {
		info.Labels = []Label{}
	}
	ids := make([]string, len(info.Labels))
	for i, l := range info.Labels {
		ids[i] = l.ID
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return info, err
	}
	if info.Name == "" && len(ids) == 0 {
		_, err = m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_chat_info WHERE device_id = ? AND chat = ?`), deviceID, chat)
	} else {
		_, err = m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_chat_info (device_id, chat, name, labels) VALUES (?, ?, ?, ?)
			ON CONFLICT (device_id, chat) DO UPDATE SET name = excluded.name, labels = excluded.labels`),
			deviceID, chat, m.vault.seal(info.Name, deviceID, chat, "name"), string(data))
	}
	if err != nil {
		return info, err
	}
	m.announce("chats", deviceID, map[string]any{"changed": chat})
	return info, nil
}
