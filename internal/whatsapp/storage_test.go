package whatsapp

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
)

// TestStorage runs what Relix stores against SQLite, and against PostgreSQL when
// RELIX_TEST_POSTGRES holds the connection string of an empty database.
func TestStorage(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		db := config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}
		testEncryptStored(t, db)
		testStorage(t, db)
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("RELIX_TEST_POSTGRES")
		if dsn == "" {
			t.Skip("RELIX_TEST_POSTGRES is not set")
		}
		db := config.DatabaseConfig{Driver: "postgres", DSN: dsn, EncryptionKey: "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE="}
		testEncryptStored(t, db)
		testStorage(t, db)
	})
}

func testStorage(t *testing.T, db config.DatabaseConfig) {
	ctx := t.Context()
	open := func() *Manager {
		t.Helper()
		m, err := NewManager(ctx, config.Config{Database: db})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Error(err)
		}
	}
	const id = "628111222333"
	m := open()

	for _, want := range []string{"http://one:1", "http://two:2"} {
		check(m.SetDeviceProxy(ctx, id, want))
		if got, err := m.GetDeviceProxy(ctx, id); err != nil || got != want {
			t.Errorf("proxy = %q, %v; want %q", got, err, want)
		}
	}
	check(m.RemoveDeviceProxy(ctx, id))
	if got, err := m.GetDeviceProxy(ctx, id); err != nil || got != "" {
		t.Errorf("removed proxy = %q, %v", got, err)
	}

	key, err := m.CreateDeviceKey(ctx, id, "Website")
	check(err)
	if got, err := m.LookupDeviceKey(ctx, key); err != nil || got != id {
		t.Errorf("key belongs to %q, %v", got, err)
	}
	if keys, err := m.ListDeviceKeys(ctx, id); err != nil || len(keys) != 1 || time.Since(keys[0].CreatedAt).Abs() > time.Minute {
		t.Errorf("keys = %+v, %v", keys, err)
	}
	check(m.RevokeDeviceKey(ctx, key))
	if got, err := m.LookupDeviceKey(ctx, key); err != nil || got != "" {
		t.Errorf("revoked key belongs to %q, %v", got, err)
	}

	at := time.Now().Add(time.Hour).Truncate(time.Second)
	scheduled, err := m.ScheduleMessage(ctx, id, "628999", "later", at)
	check(err)
	if list, err := m.ListScheduledMessages(ctx, id); err != nil || len(list) != 1 || !list[0].ScheduledAt.Equal(at) {
		t.Errorf("scheduled = %+v, %v", list, err)
	}
	check(m.CancelScheduledMessage(ctx, scheduled.ID))

	queued, err := m.EnqueueMessage(ctx, id, "628999", "now")
	check(err)
	if list, err := m.ListQueuedMessages(ctx, id); err != nil || len(list) != 1 || list[0].Status != "pending" {
		t.Errorf("queue = %+v, %v", list, err)
	}
	check(m.CancelQueuedMessage(ctx, queued.ID))

	check(m.saveWebhookURL(ctx, id, "https://one.example"))
	check(m.saveWebhookURL(ctx, id, "https://two.example"))
	check(m.UpdateAISettings(ctx, func(s *AISettings) { s.SystemPrompt = "Be nice" }))
	testHistory(t, m)
	testAISkills(t, m)
	testPlaces(t, m)
	testStickers(t, m)
	testReceipts(t, m)
	testLinks(t, m)
	testSentLinks(t, m)
	testReplies(t, m)
	testBroadcasts(t, m)
	testScheduling(t, m)
	testHealth(t, m)
	m.db.Close()

	m = open() // a restart keeps everything
	defer m.db.Close()
	if got := m.loadWebhookURLs(ctx)[id]; got != "https://two.example" {
		t.Errorf("webhook = %q", got)
	}
	if s := m.AISettings(); s.SystemPrompt != "Be nice" {
		t.Errorf("AI settings = %+v", s)
	}
	if s := m.HistorySettings(); !s.Save || s.Days != 90 {
		t.Errorf("history settings = %+v", s)
	}
	if list, _, err := m.ChatMessages(ctx, ownNumber, budi.String(), "", 10); err != nil || len(list) != 2 || list[1].ID != "K2" {
		t.Errorf("messages = %+v, %v", list, err)
	}
}
