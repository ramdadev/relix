package whatsapp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow/types"
)

type aiRequest struct {
	Messages []struct{ Role, Content string }
}

// fakeAI answers "reply N" and records what it was asked.
func fakeAI(t *testing.T) (url string, requests *[]aiRequest) {
	requests = &[]aiRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req aiRequest
		json.NewDecoder(r.Body).Decode(&req)
		*requests = append(*requests, req)
		fmt.Fprintf(w, `{"choices":[{"message":{"content":"reply %d"}}]}`, len(*requests))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, requests
}

func newAIManager(t *testing.T, dsn string, cfg config.AIConfig) *Manager {
	t.Helper()
	m, err := NewManager(t.Context(), config.Config{Database: config.DatabaseConfig{DSN: dsn}, AI: cfg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.db.Close() })
	return m
}

func TestAIAnswer(t *testing.T) {
	url, requests := fakeAI(t)
	m := newAIManager(t, filepath.Join(t.TempDir(), "relix.db"), config.AIConfig{})
	d := linkedDevice(m)

	n := 0
	record := func(chat, sender types.JID, text string) (id string) {
		n++
		id = fmt.Sprint("M", n)
		d.record(t.Context(), incoming(id, chat, sender, time.Now(), textMessage(text)))
		return id
	}
	ask := func(chat, sender types.JID, want string) {
		t.Helper()
		got, err := m.aiAnswer(t.Context(), d, chat, sender, record(chat, sender, "hi"), "hi")
		if err != nil || got != want {
			t.Errorf("answer in %s = %q, %v; want %q", chat, got, err, want)
		}
		if got != "" {
			record(chat, own, got)
		}
	}
	update := func(change func(*AISettings)) {
		t.Helper()
		if err := m.UpdateAISettings(t.Context(), change); err != nil {
			t.Fatal(err)
		}
	}

	ask(budi, budi, "") // off until set up
	update(func(s *AISettings) {
		s.Enabled, s.Provider, s.Model, s.BaseURL, s.MaxHistory = true, "openai", "test", url, 4
	})
	ask(budi, budi, "reply 1") // no restart needed
	ask(group, budi, "")       // groups are skipped unless asked for
	ask(types.StatusBroadcastJID, budi, "")
	ask(types.NewJID("1", types.NewsletterServer), budi, "")

	update(func(s *AISettings) { s.SkipGroups = false })
	ask(group, budi, "reply 2")
	ask(group, sari, "reply 3")
	ask(types.StatusBroadcastJID, budi, "")
	for i, req := range (*requests)[1:] {
		if len(req.Messages) != 1 {
			t.Errorf("group request %d carries another chat's history: %v", i, req.Messages)
		}
	}

	for i := range 4 {
		ask(budi, budi, fmt.Sprintf("reply %d", i+4))
	}
	last := (*requests)[len(*requests)-1].Messages
	if len(last) != 3 || last[0].Role != "user" || last[len(last)-1].Role != "user" {
		t.Errorf("trimmed history = %v; want 3 messages that start and end with the user", last)
	}

	update(func(s *AISettings) { s.DisabledDevices = []string{d.id} })
	ask(budi, budi, "")
}

func TestAIReplyDelay(t *testing.T) {
	requests := make(chan aiRequest, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req aiRequest
		json.NewDecoder(r.Body).Decode(&req)
		requests <- req
		http.Error(w, "no", http.StatusBadRequest) // so nothing is sent; the test isn't connected
	}))
	defer srv.Close()
	m := newAIManager(t, filepath.Join(t.TempDir(), "relix.db"), config.AIConfig{})
	d := linkedDevice(m)
	if err := m.UpdateAISettings(t.Context(), func(s *AISettings) {
		s.Enabled, s.Provider, s.Model, s.BaseURL, s.ReplyDelay = true, "openai", "test", srv.URL, 1
	}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for i, text := range []string{"hi", "are you open", "today?"} {
		id := fmt.Sprint("M", i)
		d.record(t.Context(), incoming(id, budi, budi, start, textMessage(text)))
		m.replyWithAI(d, budi, budi, id, text)
	}
	select {
	case req := <-requests:
		if waited := time.Since(start); waited < time.Second {
			t.Errorf("replied after %v", waited)
		}
		if len(req.Messages) != 1 || req.Messages[0].Content != "hi\nare you open\ntoday?" {
			t.Errorf("request = %+v; want all three messages", req)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no reply")
	}
	time.Sleep(time.Second) // the waits of the earlier messages are over by now
	if len(requests) > 0 {
		t.Errorf("another reply: %+v", <-requests)
	}
}

func TestAISettingsStorage(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "relix.db")
	yaml := config.AIConfig{Provider: "anthropic", APIKey: "yaml-key", Model: "yaml-model"}
	m := newAIManager(t, dsn, yaml)
	if s := m.AISettings(); !s.Enabled || s.Model != "yaml-model" || s.SkipGroups {
		t.Errorf("settings from relix.yaml = %+v", s)
	}
	if err := m.UpdateAISettings(t.Context(), func(s *AISettings) { s.Model = "" }); err == nil {
		t.Error("enabled settings without a model should be refused")
	}
	if err := m.UpdateAISettings(t.Context(), func(s *AISettings) { s.Model = "new" }); err != nil {
		t.Fatal(err)
	}

	m = newAIManager(t, dsn, yaml)
	if s := m.AISettings(); s.Model != "new" || s.APIKey != "yaml-key" {
		t.Errorf("after a restart = %+v", s)
	}
	if err := m.ResetAISettings(t.Context()); err != nil {
		t.Fatal(err)
	}
	m = newAIManager(t, dsn, yaml) // relix.yaml doesn't come back
	if s := m.AISettings(); s.Enabled || s.APIKey != "" || s.Model != "" {
		t.Errorf("after a reset = %+v", s)
	}
}
