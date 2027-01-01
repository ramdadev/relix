package whatsapp

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/ai"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

const (
	historySettingsKey = "history"
	defaultHistoryDays = 30
	unsavedHistory     = 24 * time.Hour // how long messages stay in memory when they aren't saved
	maxChats           = 1000
	// MaxHistoryPage is the most messages one request returns.
	MaxHistoryPage = 200
	// A message's position is its time in seconds times posPerSecond, plus its place within
	// that second, because WhatsApp timestamps have no fractions.
	posPerSecond = 1_000_000
)

// HistorySettings controls what happens to messages.
type HistorySettings struct {
	Save bool `json:"save"` // false keeps them in memory only, for at most a day
	Days int  `json:"days"` // delete saved messages older than this; 0 = never
}

// ErrInvalidHistorySettings explains why settings were refused.
var ErrInvalidHistorySettings = errors.New("days must be between 0 and 3650")

// ErrNoOldestMessage means the phone can't be asked for more, because it needs a message to start from.
var ErrNoOldestMessage = errors.New("this chat has no messages yet, so there is nothing to look back from")

// Reaction is one person's emoji on a message.
type Reaction struct {
	Sender string `json:"sender"`
	Emoji  string `json:"emoji"`
}

// Message is a stored message as the API shows it.
type Message struct {
	ID         string            `json:"id"`
	Chat       string            `json:"chat"`
	Sender     string            `json:"sender"`
	SenderName string            `json:"sender_name,omitempty"`
	FromMe     bool              `json:"from_me"`
	Type       string            `json:"type"` // text, image, video, audio, document, sticker, location, contact, poll
	Text       string            `json:"text,omitempty"`
	MediaMime  string            `json:"media_mime,omitempty"`
	Link       *Link             `json:"link,omitempty"` // the first link in the text, when its preview is known
	Quoted     string            `json:"quoted,omitempty"`
	Mentions   map[string]string `json:"mentions,omitempty"` // names of people tagged in text and quoted, by what stands after the @
	Reactions  []Reaction        `json:"reactions,omitempty"`
	Edited     bool              `json:"edited,omitempty"`
	Revoked    bool              `json:"revoked,omitempty"`
	Starred    bool              `json:"starred,omitempty"`
	Pinned     bool              `json:"pinned,omitempty"`
	Status     string            `json:"status,omitempty"` // of messages from this number: sent, delivered or read
	Time       time.Time         `json:"time"`
}

// Chat is a conversation in the inbox.
type Chat struct {
	Chat string `json:"chat"`
	Name string `json:"name,omitempty"` // empty for groups and unknown people without a custom name
	ChatInfo
	ChatPlace
	Unread      int     `json:"unread"`
	LastMessage Message `json:"last_message"`
}

// messageDB is where messages live: Relix's own database, or memory when they aren't saved.
type messageDB struct {
	*sql.DB
	driver string
}

func (db messageDB) sql(query string) string { return rewrite(db.driver, query) }

type history struct {
	mu       sync.RWMutex // held for reading by every query, so the database isn't swapped underneath
	settings HistorySettings
	db       messageDB
	saveMu   sync.Mutex // one settings change at a time
	writeMu  sync.Mutex // positions and reactions are read before they are written
}

// createMessages makes the table for messages. The vault encrypts text, sender_name, quoted, reactions and raw.
func createMessages(ctx context.Context, db messageDB) error {
	blob := "BLOB"
	if db.driver == "pgx" {
		blob = "BYTEA"
	}
	for _, query := range []string{
		`CREATE TABLE IF NOT EXISTS relix_messages (
			device_id   TEXT NOT NULL,
			id          TEXT NOT NULL,
			chat        TEXT NOT NULL,
			sender      TEXT NOT NULL,
			sender_name TEXT NOT NULL,
			from_me     INTEGER NOT NULL,
			type        TEXT NOT NULL,
			text        TEXT NOT NULL,
			mime        TEXT NOT NULL,
			quoted      TEXT NOT NULL,
			reactions   TEXT NOT NULL DEFAULT '',
			edited      INTEGER NOT NULL DEFAULT 0,
			revoked     INTEGER NOT NULL DEFAULT 0,
			starred     INTEGER NOT NULL DEFAULT 0,
			pinned      INTEGER NOT NULL DEFAULT 0,
			receipt     INTEGER NOT NULL DEFAULT 0,
			unread      INTEGER NOT NULL,
			pos         BIGINT NOT NULL,
			expires     BIGINT NOT NULL,
			raw_chat    TEXT NOT NULL,
			raw_sender  TEXT NOT NULL,
			raw         ` + blob + `,
			PRIMARY KEY (device_id, id)
		)`,
		`CREATE INDEX IF NOT EXISTS relix_messages_chat ON relix_messages (device_id, chat, pos)`,
		`CREATE INDEX IF NOT EXISTS relix_messages_pos ON relix_messages (pos)`,
		`CREATE TABLE IF NOT EXISTS relix_group_receipts (
			device_id TEXT NOT NULL,
			id        TEXT NOT NULL,
			member    TEXT NOT NULL,
			sent      BIGINT NOT NULL,
			level     INTEGER NOT NULL,
			delivered_at BIGINT NOT NULL DEFAULT 0,
			read_at      BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (device_id, id, member)
		)`,
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	for _, added := range []struct{ table, column, kind string }{ // later than the table
		{"relix_messages", "receipt", "INTEGER"},           // v1.5.2
		{"relix_group_receipts", "delivered_at", "BIGINT"}, // v1.6.8
		{"relix_group_receipts", "read_at", "BIGINT"},
	} {
		if rows, err := db.QueryContext(ctx, `SELECT `+added.column+` FROM `+added.table+` LIMIT 1`); err == nil {
			if err := rows.Close(); err != nil {
				return err
			}
			continue
		}
		if _, err := db.ExecContext(ctx, `ALTER TABLE `+added.table+` ADD COLUMN `+added.column+` `+added.kind+` NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	return nil
}

func openMemory(ctx context.Context) (messageDB, error) {
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return messageDB{}, err
	}
	conn.SetMaxOpenConns(1) // every connection would get its own empty database
	db := messageDB{conn, "sqlite"}
	return db, createMessages(ctx, db)
}

func (m *Manager) initHistory(ctx context.Context, dbCfg config.DatabaseConfig) error {
	saved := messageDB{m.db, m.dbDriver}
	if err := createMessages(ctx, saved); err != nil {
		return err
	}
	if err := m.initLabels(ctx); err != nil {
		return err
	}
	if err := m.initAISkills(ctx); err != nil {
		return err
	}
	if err := m.initStickers(ctx); err != nil {
		return err
	}
	if err := m.initVault(ctx, dbCfg); err != nil {
		return err
	}
	m.history.settings = HistorySettings{Save: true, Days: defaultHistoryDays}
	var data string
	err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT value FROM relix_settings WHERE name = ?`), historySettingsKey).Scan(&data)
	if err == nil {
		err = json.Unmarshal([]byte(data), &m.history.settings)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("message history settings: %w", err)
	}
	m.history.db = saved
	if !m.history.settings.Save {
		if m.history.db, err = openMemory(ctx); err != nil {
			return err
		}
	}
	m.cleanHistory(ctx)
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.cleanHistory(ctx)
			}
		}
	}()
	return nil
}

// oldestPos is the position below which messages are no longer kept.
func (s HistorySettings) oldestPos() int64 {
	switch {
	case !s.Save:
		return time.Now().Add(-unsavedHistory).Unix() * posPerSecond
	case s.Days == 0:
		return 0
	}
	return time.Now().AddDate(0, 0, -s.Days).Unix() * posPerSecond
}

func (m *Manager) cleanHistory(ctx context.Context) {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	if _, err := db.ExecContext(ctx, db.sql(`DELETE FROM relix_messages WHERE pos < ? OR (expires > 0 AND expires < ?)`),
		m.history.settings.oldestPos(), time.Now().Unix()); err != nil && ctx.Err() == nil {
		slog.Warn("deleting old messages failed", "err", err)
	}
	m.cleanGroupReceipts(ctx)
}

// HistorySettings returns how messages are kept.
func (m *Manager) HistorySettings() HistorySettings {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	return m.history.settings
}

// UpdateHistorySettings changes how messages are kept and deletes those that no longer qualify.
// Turning saving off deletes everything saved so far.
func (m *Manager) UpdateHistorySettings(ctx context.Context, change func(*HistorySettings)) (HistorySettings, error) {
	m.history.saveMu.Lock()
	defer m.history.saveMu.Unlock()
	old := m.HistorySettings()
	s := old
	change(&s)
	if s.Days < 0 || s.Days > 3650 {
		return old, ErrInvalidHistorySettings
	}

	data, err := json.Marshal(s)
	if err != nil {
		return old, err
	}

	m.history.mu.Lock()
	previous := m.history.db
	next := previous
	if s.Save {
		next = messageDB{m.db, m.dbDriver}
	} else if old.Save {
		if next, err = openMemory(ctx); err != nil {
			m.history.mu.Unlock()
			return old, err
		}
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err == nil {
		defer tx.Rollback()
		_, err = tx.ExecContext(ctx, m.rewrite(`INSERT INTO relix_settings (name, value) VALUES (?, ?)
			ON CONFLICT (name) DO UPDATE SET value = excluded.value`), historySettingsKey, string(data))
	}
	if err == nil && !s.Save {
		_, err = tx.ExecContext(ctx, `DELETE FROM relix_messages`)
		if err == nil {
			_, err = tx.ExecContext(ctx, `DELETE FROM relix_group_receipts`)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		m.history.mu.Unlock()
		if next != previous && next.DB != m.db {
			next.Close()
		}
		return old, err
	}
	m.history.settings, m.history.db = s, next
	if previous != next && previous.DB != m.db {
		previous.Close()
	}
	m.history.mu.Unlock()

	m.cleanHistory(ctx)
	m.announce("chats", "", nil)
	return s, nil
}

// MessageCount is how many of the kept messages were sent and received since a moment.
type MessageCount struct {
	Since    time.Time `json:"since"`
	Sent     int       `json:"sent"`     // also from the phone and other linked devices
	Received int       `json:"received"` // from groups too
	Saved    bool      `json:"saved"`    // false when messages are only kept in memory, so a restart loses them
}

// CountMessages counts the messages of all numbers, without status updates.
func (m *Manager) CountMessages(ctx context.Context, since time.Time) (MessageCount, error) {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	count := MessageCount{Since: since, Saved: m.history.settings.Save}
	err := db.QueryRowContext(ctx, db.sql(`SELECT COALESCE(SUM(from_me), 0), COALESCE(SUM(1 - from_me), 0)
		FROM relix_messages WHERE pos >= ? AND chat <> 'status@broadcast'`), since.Unix()*posPerSecond).Scan(&count.Sent, &count.Received)
	return count, err
}

// announce tells dashboards and other WebSocket clients about a change to the stored chats.
func (m *Manager) announce(event, deviceID string, fields map[string]any) {
	payload := map[string]any{"event": event}
	if deviceID != "" {
		payload["device_id"] = deviceID
	}
	for k, v := range fields {
		payload[k] = v
	}
	data, _ := json.Marshal(payload)
	m.Hub.Broadcast(data)
}

const messageColumns = `m.id, m.chat, m.sender, m.sender_name, m.from_me, m.type, m.text, m.mime, m.quoted, m.reactions,
	m.edited, m.revoked, m.starred, m.pinned, m.receipt, m.pos`

func (m *Manager) scanMessage(deviceID string, scan func(...any) error, more ...any) (Message, error) {
	var msg Message
	var reactions string
	var fromMe, edited, revoked, starred, pinned, receipt int
	var pos int64
	err := scan(append([]any{&msg.ID, &msg.Chat, &msg.Sender, &msg.SenderName, &fromMe, &msg.Type, &msg.Text, &msg.MediaMime,
		&msg.Quoted, &reactions, &edited, &revoked, &starred, &pinned, &receipt, &pos}, more...)...)
	if err != nil {
		return msg, err
	}
	msg.FromMe, msg.Edited, msg.Revoked, msg.Starred, msg.Pinned = fromMe == 1, edited == 1, revoked == 1, starred == 1, pinned == 1
	if receipt > 0 && receipt < len(receiptStatus) {
		msg.Status = statusOf(deviceID, msg.Chat, receipt)
	}
	msg.Time = time.Unix(pos/posPerSecond, 0).UTC()
	for column, value := range map[string]*string{"text": &msg.Text, "sender_name": &msg.SenderName, "quoted": &msg.Quoted, "reactions": &reactions} {
		if *value, err = m.vault.open(*value, deviceID, msg.ID, column); err != nil {
			return msg, err
		}
	}
	if reactions != "" {
		if err := json.Unmarshal([]byte(reactions), &msg.Reactions); err != nil {
			return msg, err
		}
	}
	return msg, nil
}

// Chats lists the conversations of a number, the most recent first.
func (m *Manager) Chats(ctx context.Context, deviceID string) ([]Chat, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	chats, err := m.loadChats(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	infos, err := m.chatInfos(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	places, err := m.chatPlaces(ctx, d)
	if err != nil {
		return nil, err
	}
	names := d.mentions()
	names.infos = infos
	last := make([]*Message, len(chats))
	for i := range chats {
		last[i] = &chats[i].LastMessage
		chats[i].ChatInfo, chats[i].ChatPlace = infos[chats[i].Chat], places[chats[i].Chat]
		if chats[i].Labels == nil {
			chats[i].Labels = []Label{}
		}
		chats[i].Name = cmp.Or(names.person(ctx, parseJID(chats[i].Chat)), chats[i].Name)
	}
	m.addNames(ctx, deviceID, last...)
	return chats, nil
}

func (m *Manager) loadChats(ctx context.Context, deviceID string) ([]Chat, error) {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	now := time.Now().Unix()
	rows, err := db.QueryContext(ctx, db.sql(`SELECT `+messageColumns+`, c.unread, COALESCE((
			SELECT n.id || ' ' || n.sender_name FROM relix_messages n WHERE n.device_id = m.device_id AND n.chat = m.chat
				AND n.from_me = 0 AND n.sender_name <> '' ORDER BY n.pos DESC LIMIT 1
		), '') FROM relix_messages m JOIN (
			SELECT chat, MAX(pos) AS pos, SUM(unread) AS unread FROM relix_messages
			WHERE device_id = ? AND chat <> 'status@broadcast' AND (expires = 0 OR expires > ?) GROUP BY chat
		) c ON m.chat = c.chat AND m.pos = c.pos WHERE m.device_id = ? ORDER BY m.pos DESC LIMIT ?`), deviceID, now, deviceID, maxChats)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	chats := []Chat{}
	for rows.Next() {
		var chat Chat
		var named string // the ID of the message with the sender's name, a space, and that name encrypted
		if chat.LastMessage, err = m.scanMessage(deviceID, rows.Scan, &chat.Unread, &named); err != nil {
			return nil, err
		}
		if i := strings.LastIndexByte(named, ' '); i >= 0 {
			if chat.Name, err = m.vault.open(named[i+1:], deviceID, named[:i], "sender_name"); err != nil {
				return nil, err
			}
		}
		chat.Chat = chat.LastMessage.Chat
		if parseJID(chat.Chat).Server == types.GroupServer {
			chat.Name = "" // that is the last person who wrote, not the group
		}
		chats = append(chats, chat)
	}
	return chats, rows.Err()
}

// contactName is what the phone's address book, or else the contact, calls this chat.
func (d *device) contactName(ctx context.Context, chat string) string {
	jid := parseJID(chat)
	if jid.Server == types.GroupServer || d.wac == nil || d.wac.Store.Contacts == nil {
		return ""
	}
	addresses := []types.JID{jid}
	if jid.Server == types.DefaultUserServer { // names can also be known under the hidden ID only
		if lid, err := d.wac.Store.LIDs.GetLIDForPN(ctx, jid); err == nil && !lid.IsEmpty() {
			addresses = append(addresses, lid)
		}
	}
	var same types.ContactInfo
	for _, address := range addresses {
		contact, err := d.wac.Store.Contacts.GetContact(ctx, address)
		if err != nil {
			continue
		}
		same = mergeContacts(same, contact)
	}
	return whatsappName(same)
}

// ChatMessages returns messages of a chat in the order they were sent: the latest ones,
// or those just before the message with the ID in before.
func (m *Manager) ChatMessages(ctx context.Context, deviceID, chat, before string, limit int) (messages []Message, more bool, err error) {
	messages, more, err = m.loadMessages(ctx, deviceID, chat, before, limit)
	shown := make([]*Message, len(messages))
	for i := range messages {
		shown[i] = &messages[i]
	}
	m.addNames(ctx, deviceID, shown...)
	return messages, more, err
}

func (m *Manager) loadMessages(ctx context.Context, deviceID, chat, before string, limit int) (messages []Message, more bool, err error) {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	query := `SELECT ` + messageColumns + `, CASE WHEN m.type = 'text' THEN m.raw END FROM relix_messages m WHERE m.device_id = ? AND m.chat = ? AND (m.expires = 0 OR m.expires > ?)`
	args := []any{deviceID, parseJID(chat).String(), time.Now().Unix()}
	if before != "" {
		query += ` AND m.pos < (SELECT pos FROM relix_messages WHERE device_id = ? AND id = ?)`
		args = append(args, deviceID, before)
	}
	limit = min(max(limit, 1), MaxHistoryPage)
	rows, err := db.QueryContext(ctx, db.sql(query+` ORDER BY m.pos DESC LIMIT ?`), append(args, limit+1)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	messages = []Message{}
	for rows.Next() {
		var raw []byte
		msg, err := m.scanMessage(deviceID, rows.Scan, &raw)
		if err != nil {
			return nil, false, err
		}
		m.addLink(deviceID, &msg, raw)
		messages = append(messages, msg)
	}
	if len(messages) > limit {
		messages, more = messages[:limit], true
	}
	slices.Reverse(messages)
	return messages, more, rows.Err()
}

// MarkChatRead resets the unread count of a chat in Relix. The sender isn't told; that is what MarkRead does.
func (m *Manager) MarkChatRead(ctx context.Context, deviceID, chat string) error {
	chat = parseJID(chat).String()
	n, err := m.changeMessages(ctx, `UPDATE relix_messages SET unread = 0 WHERE device_id = ? AND chat = ? AND unread = 1`, deviceID, chat)
	if n > 0 {
		m.announce("chats", deviceID, map[string]any{"read": chat})
	}
	return err
}

func (m *Manager) changeMessages(ctx context.Context, query string, args ...any) (int64, error) {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	res, err := m.history.db.ExecContext(ctx, m.history.db.sql(query), args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// storedMessage is what gets written for a new message.
type storedMessage struct {
	Message
	unread             bool
	receipt            int // see receiptSent
	expires            int64
	rawChat, rawSender types.JID
	raw                *waE2E.Message // nil when it must not be available later
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// insertMessage reports whether the message was new. The caller must hold history.mu.
func (m *Manager) insertMessage(ctx context.Context, db messageDB, tx execer, deviceID string, s storedMessage) (bool, error) {
	var raw []byte
	if s.raw != nil {
		var err error
		if raw, err = proto.Marshal(s.raw); err != nil {
			return false, err
		}
	}
	reactions := ""
	if len(s.Reactions) > 0 {
		data, err := json.Marshal(s.Reactions)
		if err != nil {
			return false, err
		}
		reactions = string(data)
	}
	clean := func(text string) string { return strings.ReplaceAll(text, "\x00", "") } // PostgreSQL refuses these
	id := clean(s.ID)
	seal := func(text, column string) string { return m.vault.seal(clean(text), deviceID, id, column) }
	second := s.Time.Unix() * posPerSecond
	res, err := tx.ExecContext(ctx, db.sql(`INSERT INTO relix_messages (device_id, id, chat, sender, sender_name, from_me, type, text,
			mime, quoted, reactions, edited, starred, receipt, unread, expires, raw_chat, raw_sender, raw, pos)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
			(SELECT COALESCE(MAX(pos) + 1, ?) FROM relix_messages WHERE device_id = ? AND chat = ? AND pos >= ? AND pos < ?))
		ON CONFLICT (device_id, id) DO NOTHING`),
		deviceID, id, s.Chat, s.Sender, seal(s.SenderName, "sender_name"), flag(s.FromMe), s.Type, seal(s.Text, "text"),
		clean(s.MediaMime), seal(s.Quoted, "quoted"), seal(reactions, "reactions"), flag(s.Edited), flag(s.Starred), s.receipt, flag(s.unread), s.expires,
		s.rawChat.String(), s.rawSender.String(), m.vault.sealBytes(raw, deviceID, id, "raw"),
		second, deviceID, s.Chat, second, second+posPerSecond)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// addMessage stores one message and shows it in open dashboards.
func (m *Manager) addMessage(ctx context.Context, deviceID string, s storedMessage) error {
	m.history.writeMu.Lock()
	m.history.mu.RLock()
	db := m.history.db
	added, err := m.insertMessage(ctx, db, db, deviceID, s)
	m.history.mu.RUnlock()
	m.history.writeMu.Unlock()
	if added && (s.expires == 0 || s.expires > time.Now().Unix()) {
		s.Time, s.Status = time.Unix(s.Time.Unix(), 0).UTC(), statusOf(deviceID, s.Chat, s.receipt)
		s.Link = linkPreview(s.raw, s.Text)
		m.addNames(ctx, deviceID, &s.Message)
		m.announce("chat", deviceID, map[string]any{"message": s.Message, "new": true})
	}
	return err
}

// importMessages stores older messages, given in the order they were sent, and returns how many were new.
func (m *Manager) importMessages(ctx context.Context, deviceID string, messages []storedMessage) (added int, err error) {
	m.history.writeMu.Lock()
	defer m.history.writeMu.Unlock()
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db, oldest, now := m.history.db, m.history.settings.oldestPos(), time.Now().Unix()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, s := range messages {
		if s.Time.Unix()*posPerSecond < oldest || (s.expires > 0 && s.expires < now) {
			continue
		}
		isNew, err := m.insertMessage(ctx, db, tx, deviceID, s)
		if err != nil {
			return 0, err
		}
		if isNew {
			added++
		}
	}
	return added, tx.Commit()
}

// updateMessage applies a change to a stored message and shows it in open dashboards.
// Nothing happens when the message isn't stored or the condition doesn't hold.
func (m *Manager) updateMessage(ctx context.Context, deviceID, id, assignments string, values []any, condition string, args ...any) error {
	query := `UPDATE relix_messages SET ` + assignments + ` WHERE device_id = ? AND id = ?`
	if condition != "" {
		query += ` AND ` + condition
	}
	n, err := m.changeMessages(ctx, query, slices.Concat(values, []any{deviceID, id}, args)...)
	if err != nil || n == 0 {
		return err
	}
	m.announceMessage(ctx, deviceID, id)
	return nil
}

func (m *Manager) announceMessage(ctx context.Context, deviceID, id string) {
	m.history.mu.RLock()
	db := m.history.db
	var raw []byte
	msg, err := m.scanMessage(deviceID, db.QueryRowContext(ctx, db.sql(`SELECT `+messageColumns+`, CASE WHEN m.type = 'text' THEN m.raw END
		FROM relix_messages m WHERE m.device_id = ? AND m.id = ?`), deviceID, id).Scan, &raw)
	m.history.mu.RUnlock()
	if err == nil {
		m.addLink(deviceID, &msg, raw)
		m.addNames(ctx, deviceID, &msg)
		m.announce("chat", deviceID, map[string]any{"message": msg})
	}
}

// setReaction replaces what one person thinks of a message. An empty emoji takes it back.
func (m *Manager) setReaction(ctx context.Context, deviceID, chat, id, sender, emoji string) error {
	m.history.writeMu.Lock()
	defer m.history.writeMu.Unlock()
	m.history.mu.RLock()
	db := m.history.db
	msg, err := m.scanMessage(deviceID, db.QueryRowContext(ctx, db.sql(`SELECT `+messageColumns+` FROM relix_messages m
		WHERE m.device_id = ? AND m.id = ? AND m.chat = ?`), deviceID, id, chat).Scan)
	m.history.mu.RUnlock()
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	reactions := slices.DeleteFunc(msg.Reactions, func(r Reaction) bool { return r.Sender == sender })
	if emoji != "" {
		reactions = append(reactions, Reaction{Sender: sender, Emoji: strings.ReplaceAll(emoji, "\x00", "")})
	}
	data := []byte{}
	if len(reactions) > 0 {
		if data, err = json.Marshal(reactions); err != nil {
			return err
		}
	}
	return m.updateMessage(ctx, deviceID, id, `reactions = ?`, []any{m.vault.seal(string(data), deviceID, id, "reactions")}, "")
}

func (m *Manager) deleteMessages(ctx context.Context, deviceID, condition string, args ...any) {
	query := `DELETE FROM relix_messages WHERE device_id = ?`
	if condition != "" {
		query += ` AND ` + condition
	}
	n, err := m.changeMessages(ctx, query, append([]any{deviceID}, args...)...)
	if err != nil {
		slog.Warn("deleting messages failed", "device", deviceID, "err", err)
	}
	if n > 0 {
		m.announce("chats", deviceID, nil)
	}
}

// originalMessage rebuilds a message as WhatsApp delivered it, for actions that need more than its text.
func (m *Manager) originalMessage(deviceID, id string) *events.Message {
	return m.loadOriginal(`id = ? AND revoked = 0`, deviceID, id)
}

func (m *Manager) loadOriginal(condition, deviceID string, args ...any) *events.Message {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	var id, rawChat, rawSender string
	var fromMe int
	var raw []byte
	var pos int64
	err := db.QueryRow(db.sql(`SELECT id, raw_chat, raw_sender, from_me, raw, pos FROM relix_messages WHERE device_id = ? AND `+condition),
		append([]any{deviceID}, args...)...).Scan(&id, &rawChat, &rawSender, &fromMe, &raw, &pos)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Warn("reading a message failed", "device", deviceID, "err", err)
		}
		return nil
	}
	chat, chatErr := types.ParseJID(rawChat)
	sender, senderErr := types.ParseJID(rawSender)
	raw, rawErr := m.vault.openBytes(raw, deviceID, id, "raw")
	msg := &waE2E.Message{}
	if err := errors.Join(chatErr, senderErr, rawErr, proto.Unmarshal(raw, msg)); err != nil {
		slog.Warn("a stored message is unreadable", "device", deviceID, "id", id, "err", err)
		return nil
	}
	return &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: chat, Sender: sender, IsFromMe: fromMe == 1, IsGroup: chat.Server == types.GroupServer},
			ID:            id,
			Timestamp:     time.Unix(pos/posPerSecond, 0),
		},
		Message: msg,
	}
}

// recentTurns returns the conversation in a private chat up to a message, for the AI: the last
// limit texts, going back to the first silence longer than ttl.
func (m *Manager) recentTurns(ctx context.Context, deviceID, chat, id string, limit int, ttl time.Duration) ([]ai.Turn, error) {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	rows, err := db.QueryContext(ctx, db.sql(`SELECT id, from_me, text, pos FROM relix_messages
		WHERE device_id = ? AND chat = ? AND text <> '' AND (expires = 0 OR expires > ?)
			AND pos <= (SELECT pos FROM relix_messages WHERE device_id = ? AND id = ?)
		ORDER BY pos DESC LIMIT ?`), deviceID, chat, time.Now().Unix(), deviceID, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var turns []ai.Turn
	var next int64
	for rows.Next() {
		var fromMe int
		var turnID, text string
		var pos int64
		if err := rows.Scan(&turnID, &fromMe, &text, &pos); err != nil {
			return nil, err
		}
		if text, err = m.vault.open(text, deviceID, turnID, "text"); err != nil {
			return nil, err
		}
		if len(turns) > 0 && time.Duration((next-pos)/posPerSecond)*time.Second > ttl {
			break
		}
		next = pos
		turn := ai.Turn{Role: "user", Content: text}
		if fromMe == 1 {
			turn.Role = "assistant"
		}
		turns = append(turns, turn)
	}
	slices.Reverse(turns)
	merged := turns[:0]
	for _, turn := range turns { // some models insist on taking turns
		if n := len(merged); n > 0 && merged[n-1].Role == turn.Role {
			merged[n-1].Content += "\n" + turn.Content
		} else {
			merged = append(merged, turn)
		}
	}
	turns = merged
	for len(turns) > 0 && turns[0].Role == "assistant" {
		turns = turns[1:] // providers refuse a conversation that opens with the assistant
	}
	return turns, rows.Err()
}
