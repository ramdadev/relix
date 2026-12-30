package whatsapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow/types/events"
)

func testHealth(t *testing.T, m *Manager) {
	h := m.Health(t.Context())
	if h.Database.Status != healthOK || h.Database.Size == 0 || h.Outbox.Status == healthError {
		t.Errorf("health = %+v", h)
	}
}

func TestHealth(t *testing.T) {
	m := mustOpen(t, config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")})
	ctx := t.Context()
	if h := m.Health(ctx); h.Status != healthOK || h.Webhook.Status != healthOff || h.AI.Status != healthOff || h.Database.DiskFree == nil || h.Memory < 1<<20 || h.MemoryOf == "" {
		t.Errorf("without a number = %+v", h)
	}

	d := linkedDevice(m)
	online := true
	d.online = func() bool { return online }
	d.handleEvent(&events.Connected{})
	if n := m.Health(ctx).Numbers[0]; n.Status != healthOK || n.Since == nil || n.Drops != 0 {
		t.Errorf("connected = %+v", n)
	}
	online = false
	d.handleEvent(&events.Disconnected{})
	d.handleEvent(&events.Disconnected{})
	if h := m.Health(ctx); h.Status != healthError || h.Numbers[0].Connection != "disconnected" || h.Numbers[0].Drops != 1 || h.Numbers[0].Since == nil {
		t.Errorf("disconnected = %+v", h)
	}
	d.connection.note("banned", "for spam")
	d.handleEvent(&events.Disconnected{})
	if n := m.Health(ctx).Numbers[0]; n.Connection != "banned" || n.Reason != "for spam" {
		t.Errorf("banned = %+v", n)
	}
	online = true
	d.handleEvent(&events.Connected{})

	answer := http.StatusNotFound
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(answer) }))
	defer hook.Close()
	d.ownWebhook.Store(&hook.URL)
	d.postWebhook(webhookPayload{Event: "message"}, []byte("{}"))
	if h := m.Health(ctx); h.Status != healthWarning || h.Webhook.LastError != "the server answered 404 Not Found" {
		t.Errorf("wrong address = %+v", h)
	}
	answer = http.StatusOK
	d.postWebhook(webhookPayload{Event: "message"}, []byte("{}"))
	if h := m.Health(ctx); h.Status != healthOK || h.Webhook.Done != 1 || h.Webhook.LastError != "" {
		t.Errorf("working = %+v", h.Webhook)
	}
	secret := "https://example.com/secret"
	d.webhooks.note(hook.URL, &url.Error{Op: "Post", URL: secret, Err: errors.New("refused")})
	if got := m.Health(ctx).Webhook.LastError; got != "refused" {
		t.Errorf("error = %q", got)
	}
	d.ownWebhook.Store(&secret)
	if got := m.Health(ctx).Webhook; got.Status != healthOK {
		t.Errorf("after changing the address = %+v", got)
	}

	at := time.Now().Add(time.Hour)
	msg, err := m.ScheduleMessage(ctx, ownNumber, "628999", "later", at)
	if err != nil {
		t.Fatal(err)
	}
	if h := m.Health(ctx); h.Outbox.ScheduledOverdue != 0 {
		t.Errorf("not due yet = %+v", h.Outbox)
	}
	if _, err := m.db.Exec(`UPDATE relix_scheduled_messages SET scheduled_at = ? WHERE id = ?`, time.Now().UTC().Add(-time.Hour), msg.ID); err != nil {
		t.Fatal(err)
	}
	if h := m.Health(ctx); h.Outbox.ScheduledOverdue != 1 || h.Status != healthWarning {
		t.Errorf("overdue = %+v", h.Outbox)
	}

	m.db.Close()
	if h := m.Health(ctx); h.Status != healthError || h.Database.Error == "" {
		t.Errorf("without a database = %+v", h.Database)
	}
}
