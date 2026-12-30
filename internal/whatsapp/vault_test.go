package whatsapp

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"google.golang.org/protobuf/proto"
)

func openManager(t *testing.T, db config.DatabaseConfig) (*Manager, error) {
	t.Helper()
	m, err := NewManager(t.Context(), config.Config{Database: db})
	if err == nil {
		t.Cleanup(func() { m.db.Close(); m.container.Close() })
	}
	return m, err
}

func mustOpen(t *testing.T, db config.DatabaseConfig) *Manager {
	t.Helper()
	m, err := openManager(t, db)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// testEncryptStored starts with a database from before encryption. It is part of TestStorage,
// so it runs on both databases.
func testEncryptStored(t *testing.T, db config.DatabaseConfig) {
	ctx := t.Context()
	const device = "628000"
	m := mustOpen(t, db)
	raw, _ := proto.Marshal(textMessage("readable text"))
	now := time.Now().UTC()
	for _, q := range [][]any{
		{`DELETE FROM relix_settings WHERE name = ?`, vaultCheckKey},
		{`INSERT INTO relix_messages (device_id, id, chat, sender, sender_name, from_me, type, text, mime, quoted, reactions, unread, expires, raw_chat, raw_sender, raw, pos)
			VALUES (?, 'P1', ?, ?, 'readable name', 0, 'text', 'readable text', '', 'readable quote', '[{"sender":"x","emoji":"readable emoji"}]', 1, 0, ?, ?, ?, ?)`,
			device, budi.String(), budi.String(), budi.String(), budi.String(), raw, now.Unix() * posPerSecond},
		{`INSERT INTO relix_scheduled_messages (id, device_id, phone, message, scheduled_at, created_at) VALUES ('P2', ?, '1', 'readable plan', ?, ?)`, device, now.Add(time.Hour), now},
		{`INSERT INTO relix_message_queue (id, device_id, phone, message, created_at, next_retry) VALUES ('P3', ?, '1', 'readable queue', ?, ?)`, device, now, now.Add(time.Hour)},
	} {
		if _, err := m.db.ExecContext(ctx, m.rewrite(q[0].(string)), q[1:]...); err != nil {
			t.Fatal(err)
		}
	}
	m.db.Close()

	for range 2 { // the second time nothing may be encrypted again
		m = mustOpen(t, db)
		list, _, err := m.ChatMessages(ctx, device, budi.String(), "", 10)
		if err != nil || len(list) != 1 || list[0].Text != "readable text" || list[0].SenderName != "readable name" ||
			list[0].Quoted != "readable quote" || len(list[0].Reactions) != 1 || list[0].Reactions[0].Emoji != "readable emoji" {
			t.Fatalf("messages = %+v, %v", list, err)
		}
		if evt := m.originalMessage(device, "P1"); evt == nil || evt.Message.GetConversation() != "readable text" {
			t.Errorf("original = %+v", evt)
		}
		if chats, err := m.loadChats(ctx, device); err != nil || len(chats) != 1 || chats[0].Name != "readable name" {
			t.Errorf("chats = %+v, %v", chats, err)
		}
		if list, err := m.ListScheduledMessages(ctx, device); err != nil || len(list) != 1 || list[0].Message != "readable plan" {
			t.Errorf("scheduled = %+v, %v", list, err)
		}
		if list, err := m.ListQueuedMessages(ctx, device); err != nil || len(list) != 1 || list[0].Message != "readable queue" {
			t.Errorf("queue = %+v, %v", list, err)
		}
		m.db.Close()
	}

	m = mustOpen(t, db)
	for _, query := range []string{
		`SELECT text || sender_name || quoted || reactions FROM relix_messages WHERE device_id = '628000'`,
		`SELECT message FROM relix_scheduled_messages WHERE device_id = '628000'`,
		`SELECT message FROM relix_message_queue WHERE device_id = '628000'`,
	} {
		var stored string
		if err := m.db.QueryRowContext(ctx, query).Scan(&stored); err != nil || stored == "" || strings.Contains(stored, "readable") {
			t.Errorf("%s = %q, %v", query, stored, err)
		}
	}
	for _, table := range []string{"relix_messages", "relix_scheduled_messages", "relix_message_queue"} {
		if _, err := m.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE device_id = '628000'`); err != nil {
			t.Fatal(err)
		}
	}
	m.db.Close()
}

func TestEncryptionKey(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db := config.DatabaseConfig{DSN: filepath.Join(dir, "relix.db")}
	file := filepath.Join(dir, "relix.key")
	m := mustOpen(t, db)
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file = %v, %v", info, err)
	}
	key, _ := os.ReadFile(file)

	d := linkedDevice(m)
	d.handleEvent(incoming("A1", budi, budi, time.Now(), textMessage("readable text")))
	d.handleEvent(incoming("A2", budi, own, time.Now(), textMessage("readable answer")))
	if _, err := m.EnqueueMessage(ctx, ownNumber, "1", "readable queue"); err != nil {
		t.Fatal(err)
	}
	m.db.Close()
	m.container.Close()
	files, _ := filepath.Glob(db.DSN + "*")
	for _, name := range files {
		if data, err := os.ReadFile(name); err != nil || bytes.Contains(data, []byte("readable")) || bytes.Contains(data, []byte("Name of")) {
			t.Errorf("%s shows what was written (%v)", name, err)
		}
	}

	// Without the right key Relix must not start, let alone make a new one.
	os.Remove(file)
	if _, err := openManager(t, db); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("without the key: %v", err)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("a new key was made for a database that is already encrypted")
	}
	wrong := db
	wrong.EncryptionKey = "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE="
	if _, err := openManager(t, wrong); err == nil || !strings.Contains(err.Error(), "not the key") {
		t.Errorf("with another key: %v", err)
	}
	wrong.EncryptionKey = "too short"
	if _, err := openManager(t, wrong); err == nil || !strings.Contains(err.Error(), "32 random bytes") {
		t.Errorf("with a malformed key: %v", err)
	}

	configured := db // moving the key from the file to the configuration
	configured.EncryptionKey = string(key)
	m = mustOpen(t, configured)
	if list, _, err := m.ChatMessages(ctx, ownNumber, budi.String(), "", 10); err != nil || len(list) != 2 || list[1].Text != "readable answer" {
		t.Errorf("messages = %+v, %v", list, err)
	}
	if _, err := m.SaveAISkill(ctx, AISkill{Name: "Prices", Instructions: "Cheap"}); err != nil {
		t.Fatal(err)
	}
	m.db.Close()

	if err := ResetEncryption(ctx, db); err != nil {
		t.Fatal(err)
	}
	m = mustOpen(t, db)
	if list, _, err := m.ChatMessages(ctx, ownNumber, budi.String(), "", 10); err != nil || len(list) != 0 {
		t.Errorf("after a reset = %+v, %v", list, err)
	}
	if skills, err := m.AISkills(ctx); err != nil || len(skills) != 0 {
		t.Errorf("skills after a reset = %+v, %v", skills, err)
	}
}
