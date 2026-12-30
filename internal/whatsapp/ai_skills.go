package whatsapp

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.mau.fi/whatsmeow/types"
)

const (
	maxSkills       = 100
	maxSkillName    = 60
	maxInstructions = 20_000 // characters, for a skill and for the instructions of a chat
)

var ErrSkillNotFound = errors.New("skill not found")

// AISkill is a piece of knowledge or a way of working for the AI, such as a price list.
type AISkill struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
	AllChats     bool   `json:"all_chats"` // otherwise only in the chats that choose it
}

// When the AI answers in a chat. Always still needs AI replies to be on, also for the number.
const (
	AIReplyDefault = "default" // as the settings say
	AIReplyAlways  = "always"  // also in a group while the settings skip groups
	AIReplyNever   = "never"
)

// ChatAI is how the AI behaves in one chat.
type ChatAI struct {
	Reply        string   `json:"reply"`
	Instructions string   `json:"instructions"`
	Skills       []string `json:"skills"` // IDs, besides the skills for all chats
}

func (m *Manager) initAISkills(ctx context.Context) error {
	for _, query := range []string{
		// data is JSON, encrypted by the vault.
		`CREATE TABLE IF NOT EXISTS relix_ai_skills (id TEXT PRIMARY KEY, data TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS relix_ai_chats (
			device_id TEXT NOT NULL,
			chat      TEXT NOT NULL,
			data      TEXT NOT NULL,
			PRIMARY KEY (device_id, chat)
		)`,
	} {
		if _, err := m.db.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	return nil
}

// AISkills lists all skills by name.
func (m *Manager) AISkills(ctx context.Context) ([]AISkill, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id, data FROM relix_ai_skills`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	skills := []AISkill{}
	for rows.Next() {
		var id, data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		if data, err = m.vault.open(data, "skill", id); err != nil {
			return nil, err
		}
		var s AISkill
		if err := json.Unmarshal([]byte(data), &s); err != nil {
			return nil, err
		}
		skills = append(skills, s)
	}
	slices.SortFunc(skills, func(a, b AISkill) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return skills, rows.Err()
}

// SaveAISkill changes the skill with this ID, or creates one when the ID is empty.
func (m *Manager) SaveAISkill(ctx context.Context, s AISkill) (AISkill, error) {
	s.Name = cleanName(s.Name)
	s.Instructions = strings.TrimSpace(s.Instructions)
	if n := utf8.RuneCountInString(s.Name); n == 0 || n > maxSkillName {
		return s, InvalidAISettings("a skill name needs 1 to 60 characters")
	}
	if n := utf8.RuneCountInString(s.Instructions); n == 0 || n > maxInstructions {
		return s, InvalidAISettings("the instructions of a skill need 1 to 20000 characters")
	}
	m.aiSaveMu.Lock()
	defer m.aiSaveMu.Unlock()
	skills, err := m.AISkills(ctx)
	if err != nil {
		return s, err
	}
	if slices.ContainsFunc(skills, func(o AISkill) bool { return o.ID != s.ID && strings.EqualFold(o.Name, s.Name) }) {
		return s, InvalidAISettings("there is already a skill with this name")
	}
	if s.ID == "" {
		if len(skills) >= maxSkills {
			return s, InvalidAISettings("there can be at most 100 skills")
		}
		s.ID = uuid.New().String()
	} else if !slices.ContainsFunc(skills, func(o AISkill) bool { return o.ID == s.ID }) {
		return s, ErrSkillNotFound
	}
	data, err := json.Marshal(s)
	if err != nil {
		return s, err
	}
	_, err = m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_ai_skills (id, data) VALUES (?, ?)
		ON CONFLICT (id) DO UPDATE SET data = excluded.data`), s.ID, m.vault.seal(string(data), "skill", s.ID))
	return s, err
}

// DeleteAISkill removes a skill, also from the chats that use it.
func (m *Manager) DeleteAISkill(ctx context.Context, id string) error {
	m.aiSaveMu.Lock()
	defer m.aiSaveMu.Unlock()
	res, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_ai_skills WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return cmp.Or(err, ErrSkillNotFound)
	}
	return nil
}

// chatAI reads what was set for a chat. Skills may include deleted ones.
func (m *Manager) chatAI(ctx context.Context, deviceID, chat string) (ChatAI, error) {
	c := ChatAI{Reply: AIReplyDefault, Skills: []string{}}
	var data string
	err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT data FROM relix_ai_chats WHERE device_id = ? AND chat = ?`), deviceID, chat).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if data, err = m.vault.open(data, "chat ai", deviceID, chat); err != nil {
		return c, err
	}
	return c, json.Unmarshal([]byte(data), &c)
}

// ChatAI tells how the AI behaves in a chat.
func (m *Manager) ChatAI(ctx context.Context, deviceID, chat string) (ChatAI, error) {
	c, err := m.chatAI(ctx, deviceID, parseJID(chat).String())
	if err != nil {
		return c, err
	}
	skills, err := m.AISkills(ctx)
	c.Skills = slices.DeleteFunc(c.Skills, func(id string) bool {
		return !slices.ContainsFunc(skills, func(s AISkill) bool { return s.ID == id })
	})
	return c, err
}

// UpdateChatAI changes how the AI behaves in a chat, from the next message on.
func (m *Manager) UpdateChatAI(ctx context.Context, deviceID, chat string, change func(*ChatAI)) (ChatAI, error) {
	if _, server, ok := strings.Cut(chat, "@"); ok && server != types.DefaultUserServer && server != types.HiddenUserServer && server != types.GroupServer {
		return ChatAI{}, InvalidAISettings("the AI only answers people and groups")
	}
	jid := parseJID(chat)
	m.aiSaveMu.Lock()
	defer m.aiSaveMu.Unlock()
	c, err := m.ChatAI(ctx, deviceID, chat)
	if err != nil {
		return c, err
	}
	change(&c)
	c.Instructions = strings.TrimSpace(c.Instructions)
	if c.Reply != AIReplyDefault && c.Reply != AIReplyAlways && c.Reply != AIReplyNever {
		return c, InvalidAISettings("reply must be default, always or never")
	}
	if utf8.RuneCountInString(c.Instructions) > maxInstructions {
		return c, InvalidAISettings("the instructions can have at most 20000 characters")
	}
	skills, err := m.AISkills(ctx)
	if err != nil {
		return c, err
	}
	chosen := []string{}
	for _, id := range c.Skills {
		if !slices.ContainsFunc(skills, func(s AISkill) bool { return s.ID == id }) {
			return c, ErrSkillNotFound
		}
		if !slices.Contains(chosen, id) {
			chosen = append(chosen, id)
		}
	}
	c.Skills = chosen

	if c.Reply == AIReplyDefault && c.Instructions == "" && len(c.Skills) == 0 {
		_, err = m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_ai_chats WHERE device_id = ? AND chat = ?`), deviceID, jid.String())
		return c, err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return c, err
	}
	_, err = m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_ai_chats (device_id, chat, data) VALUES (?, ?, ?)
		ON CONFLICT (device_id, chat) DO UPDATE SET data = excluded.data`),
		deviceID, jid.String(), m.vault.seal(string(data), "chat ai", deviceID, jid.String()))
	return c, err
}

// aiPrompt puts together everything the AI should know in a chat, the most specific part last.
func (m *Manager) aiPrompt(ctx context.Context, general string, c ChatAI) (string, error) {
	skills, err := m.AISkills(ctx)
	if err != nil {
		return "", err
	}
	var parts []string
	if general = strings.TrimSpace(general); general != "" {
		parts = append(parts, general)
	}
	for _, s := range skills {
		if s.AllChats || slices.Contains(c.Skills, s.ID) {
			parts = append(parts, "# "+s.Name+"\n\n"+s.Instructions)
		}
	}
	if c.Instructions != "" {
		parts = append(parts, "# This conversation\n\nWhere this differs from the instructions above, follow this.\n\n"+c.Instructions)
	}
	return strings.Join(parts, "\n\n"), nil
}
