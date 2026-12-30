package whatsapp

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"

	"github.com/matramdans/relix/config"
)

func TestIntegrationsMoveFromConfig(t *testing.T) {
	ctx := t.Context()
	db := config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}
	open := func(cfg config.Config) *Manager {
		t.Helper()
		cfg.Database = db
		m, err := NewManager(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { m.db.Close() })
		return m
	}

	m := open(config.Config{})
	for phone, url := range map[string]string{"1": "https://old.example", "2": "https://own.example"} {
		if err := m.saveWebhookURL(ctx, phone, url); err != nil {
			t.Fatal(err)
		}
	}

	yaml := config.Config{
		WebhookURL: "https://old.example", WebhookSecret: "s", WebhookEvents: []string{"message"}, WebhookTemplate: "{{.From}}",
		Chatwoot: config.ChatwootConfig{URL: "https://chat.example/", APIKey: "k", AccountID: 1, InboxID: 2},
		N8n:      config.N8nConfig{WebhookURL: "https://n8n.example", APIKey: "n"},
	}
	s := open(yaml).Integrations()
	token := s.Chatwoot.WebhookToken
	if token == "" || open(yaml).Integrations().Chatwoot.WebhookToken != token {
		t.Error("the address for Chatwoot has to be made once and stay the same")
	}
	if s.Webhook.URL != yaml.WebhookURL || s.Webhook.Secret != "s" || !slices.Equal(s.Webhook.Events, yaml.WebhookEvents) || s.Webhook.Template != "{{.From}}" ||
		s.Chatwoot != (ChatwootSettings{URL: "https://chat.example", APIKey: "k", AccountID: 1, InboxID: 2, PauseAI: true, WebhookToken: token}) || s.N8n != (N8nSettings{"https://n8n.example", "n"}) {
		t.Errorf("moved = %+v", s)
	}
	// Copies of the default that older versions made are gone, so these numbers follow it.
	if urls := m.loadWebhookURLs(ctx); len(urls) != 1 || urls["2"] != "https://own.example" {
		t.Errorf("own URLs = %v", urls)
	}

	// From then on the dashboard counts, also when it turned something off.
	m = open(yaml)
	if err := m.UpdateIntegrations(ctx, func(s *Integrations) { s.Webhook.URL, s.Chatwoot.URL = "", "" }); err != nil {
		t.Fatal(err)
	}
	if s := open(yaml).Integrations(); s.Webhook.URL != "" || s.Chatwoot != chatwootOff || s.N8n.APIKey != "n" {
		t.Errorf("after a restart = %+v", s)
	}
}

func TestIntegrationsForward(t *testing.T) {
	ctx := t.Context()
	got := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/n8n" {
			body = []byte(r.Header.Get("X-N8N-API-KEY"))
		}
		signed := ""
		if r.Header.Get("X-Relix-Signature") != "" {
			signed = " signed"
		}
		got <- r.URL.Path + " " + string(body) + signed
	}))
	defer srv.Close()
	m, err := NewManager(ctx, config.Config{Database: config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()
	d := m.newDevice(m.container.NewDevice(), "628", "", "") // made before the settings change

	if err := m.UpdateIntegrations(ctx, func(s *Integrations) {
		s.Webhook = WebhookSettings{URL: srv.URL + "/hook", Secret: "s", Events: []string{"message"}, Template: "from {{.From}}"}
		s.N8n = N8nSettings{WebhookURL: srv.URL + "/n8n", APIKey: "key"}
	}); err != nil {
		t.Fatal(err)
	}
	p := webhookPayload{Event: "message", From: "629", Message: "Hi"}
	d.postWebhook(p, []byte("{}"))
	if req := <-got; req != "/hook from 629 signed" {
		t.Errorf("webhook got %q", req)
	}
	d.integrations().forward(p)
	if req := <-got; req != "/n8n key" {
		t.Errorf("n8n got %q", req)
	}
	d.postWebhook(webhookPayload{Event: "presence"}, []byte("{}"))
	if len(got) != 0 {
		t.Errorf("an event that is off was sent: %q", <-got)
	}

	for name, change := range map[string]func(*Integrations){
		"url":      func(s *Integrations) { s.Webhook.URL = "example.com" },
		"event":    func(s *Integrations) { s.Webhook.Events = []string{"nope"} },
		"template": func(s *Integrations) { s.Webhook.Template = "{{.Nope}}" },
		"chatwoot": func(s *Integrations) { s.Chatwoot.URL = "https://chat.example" },
		"n8n":      func(s *Integrations) { s.N8n.WebhookURL = "n8n" },
	} {
		if err := m.UpdateIntegrations(ctx, change); err == nil {
			t.Errorf("a wrong %s was accepted", name)
		}
	}
}
