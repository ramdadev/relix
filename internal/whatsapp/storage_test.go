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
		testStorage(t, config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")})
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("RELIX_TEST_POSTGRES")
		if dsn == "" {
			t.Skip("RELIX_TEST_POSTGRES is not set")
		}
		testStorage(t, config.DatabaseConfig{Driver: "postgres", DSN: dsn})
	})
}

func testStorage(t *testing.T, db config.DatabaseConfig) {
	ctx := t.Context()
	open := func() *Manager {
		t.Helper()
		m, err := NewManager(ctx, db, "", "", "", nil, config.AIConfig{}, config.ChatwootConfig{}, config.N8nConfig{})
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

	m.saveWebhookURL(id, "https://one.example")
	m.saveWebhookURL(id, "https://two.example")
	check(m.UpdateAISettings(ctx, func(s *AISettings) { s.SystemPrompt = "Be nice" }))
	m.db.Close()

	m = open() // a restart keeps everything
	defer m.db.Close()
	if got := m.loadWebhookURLs(ctx)[id]; got != "https://two.example" {
		t.Errorf("webhook = %q", got)
	}
	if s, saved := m.AISettings(); !saved || s.SystemPrompt != "Be nice" {
		t.Errorf("AI settings = %+v, saved %v", s, saved)
	}
}
