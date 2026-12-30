package whatsapp

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/chatwoot"
	"github.com/matramdans/relix/internal/n8n"
)

const integrationsKey = "integrations"

// Integrations says where incoming messages are forwarded to. It is stored as JSON in
// relix_settings.
type Integrations struct {
	Webhook  WebhookSettings  `json:"webhook"`
	Chatwoot ChatwootSettings `json:"chatwoot"`
	N8n      N8nSettings      `json:"n8n"`
}

// WebhookSettings holds the URL for numbers without one of their own. The rest applies to all.
type WebhookSettings struct {
	URL      string   `json:"url"`
	Secret   string   `json:"secret"`   // signs the requests; empty = unsigned
	Events   []string `json:"events"`   // empty = defaultWebhookEvents
	Template string   `json:"template"` // Go template for the body; empty = JSON
}

// ChatwootSettings is off without a URL.
type ChatwootSettings struct {
	URL       string `json:"url"`
	APIKey    string `json:"api_key"`
	AccountID int    `json:"account_id"`
	InboxID   int    `json:"inbox_id"`
}

// N8nSettings is off without a URL.
type N8nSettings struct {
	WebhookURL string `json:"webhook_url"`
	APIKey     string `json:"api_key"` // optional
}

// InvalidIntegrations explains why settings were refused.
type InvalidIntegrations string

func (e InvalidIntegrations) Error() string { return string(e) }

// IsWebURL reports whether raw is a full http or https URL.
func IsWebURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

func (s Integrations) normalized() Integrations {
	s.Webhook.URL = strings.TrimSpace(s.Webhook.URL)
	s.Webhook.Secret = strings.TrimSpace(s.Webhook.Secret)
	s.Webhook.Events = append([]string{}, s.Webhook.Events...)
	if strings.TrimSpace(s.Webhook.Template) == "" {
		s.Webhook.Template = ""
	}
	s.Chatwoot.URL = strings.TrimRight(strings.TrimSpace(s.Chatwoot.URL), "/")
	s.Chatwoot.APIKey = strings.TrimSpace(s.Chatwoot.APIKey)
	if s.Chatwoot.URL == "" {
		s.Chatwoot = ChatwootSettings{}
	}
	s.N8n.WebhookURL = strings.TrimSpace(s.N8n.WebhookURL)
	s.N8n.APIKey = strings.TrimSpace(s.N8n.APIKey)
	if s.N8n.WebhookURL == "" {
		s.N8n = N8nSettings{}
	}
	return s
}

func (s WebhookSettings) chosenEvents() []string {
	if len(s.Events) == 0 {
		return defaultWebhookEvents
	}
	return s.Events
}

func (s WebhookSettings) validate() error {
	if s.URL != "" && !IsWebURL(s.URL) {
		return InvalidIntegrations("webhook.url must be a full URL that starts with http:// or https://")
	}
	for _, event := range s.Events {
		if !slices.Contains(WebhookEvents, event) {
			return InvalidIntegrations(fmt.Sprintf("webhook.events can hold %s, not %q", strings.Join(WebhookEvents, ", "), event))
		}
	}
	if _, err := parseWebhookTemplate(s.Template); err != nil {
		return InvalidIntegrations("webhook.template: " + err.Error())
	}
	return nil
}

func (s ChatwootSettings) validate() error {
	switch {
	case s.URL == "":
		return nil
	case !IsWebURL(s.URL):
		return InvalidIntegrations("chatwoot.url must be a full URL that starts with http:// or https://")
	case s.APIKey == "":
		return InvalidIntegrations("chatwoot.api_key required")
	case s.AccountID <= 0 || s.InboxID <= 0:
		return InvalidIntegrations("chatwoot.account_id and chatwoot.inbox_id required")
	}
	return nil
}

func (s N8nSettings) validate() error {
	if s.WebhookURL != "" && !IsWebURL(s.WebhookURL) {
		return InvalidIntegrations("n8n.webhook_url must be a full URL that starts with http:// or https://")
	}
	return nil
}

// parseWebhookTemplate also tries the template, because a misspelled field only shows then.
func parseWebhookTemplate(text string) (*template.Template, error) {
	if text == "" {
		return nil, nil
	}
	t, err := template.New("webhook").Funcs(webhookFuncs).Parse(text)
	if err != nil {
		return nil, err
	}
	return t, t.Execute(&bytes.Buffer{}, webhookPayload{Event: "message", Time: time.Now()})
}

// integrations are the settings in use, ready to forward messages.
type integrations struct {
	Integrations
	template *template.Template // nil = JSON
	chatwoot *chatwoot.Client   // nil = off
	n8n      *n8n.Client        // nil = off
}

func newIntegrations(s Integrations) *integrations {
	in := &integrations{Integrations: s}
	if t, err := parseWebhookTemplate(s.Webhook.Template); err != nil {
		slog.Warn("the webhook template doesn't work, sending JSON", "err", err)
	} else {
		in.template = t
	}
	if c := s.Chatwoot; c.URL != "" {
		in.chatwoot = chatwoot.New(c.URL, c.APIKey, c.AccountID, c.InboxID)
	}
	if s.N8n.WebhookURL != "" {
		in.n8n = n8n.New(s.N8n.WebhookURL, s.N8n.APIKey)
	}
	return in
}

// forward sends a text message to Chatwoot and n8n, in the background.
func (in *integrations) forward(p webhookPayload) {
	if in.chatwoot != nil {
		go func() {
			if err := in.chatwoot.SendMessage(context.Background(), p.From, p.PushName, p.Message); err != nil {
				slog.Warn("chatwoot delivery failed", "phone", p.From, "err", err)
			}
		}()
	}
	if in.n8n != nil {
		go func() {
			if err := in.n8n.Send(context.Background(), p.From, p.PushName, p.MessageID, p.Message, p.Time); err != nil {
				slog.Warn("n8n delivery failed", "from", p.From, "err", err)
			}
		}()
	}
}

func (d *device) integrations() *integrations {
	if d.mgr != nil {
		if in := d.mgr.integrations.Load(); in != nil {
			return in
		}
	}
	return &integrations{}
}

// initIntegrations loads the saved settings. The first time, it takes them over from relix.yaml.
func (m *Manager) initIntegrations(ctx context.Context, cfg config.Config) error {
	var s Integrations
	found, err := m.loadSetting(ctx, integrationsKey, &s)
	if err != nil {
		return fmt.Errorf("saved integrations: %w", err)
	}
	if !found {
		if s, err = m.importIntegrations(ctx, cfg); err != nil {
			return err
		}
	}
	m.integrations.Store(newIntegrations(s.normalized()))
	return nil
}

func (m *Manager) importIntegrations(ctx context.Context, cfg config.Config) (Integrations, error) {
	s := Integrations{
		Webhook:  WebhookSettings{URL: cfg.WebhookURL, Secret: cfg.WebhookSecret, Events: cfg.WebhookEvents, Template: cfg.WebhookTemplate},
		Chatwoot: ChatwootSettings(cfg.Chatwoot),
		N8n:      N8nSettings(cfg.N8n),
	}.normalized()
	if w := s.Webhook; w.URL == "" && w.Secret == "" && len(w.Events) == 0 && w.Template == "" && s.Chatwoot.URL == "" && s.N8n.WebhookURL == "" {
		return s, nil // nothing to move, now or yet
	}
	// Settings that never worked are kept, so they can be corrected in the dashboard.
	for _, err := range []error{s.Webhook.validate(), s.Chatwoot.validate(), s.N8n.validate()} {
		if err != nil {
			slog.Warn("a setting from relix.yaml needs a correction in the dashboard", "err", err)
		}
	}
	// Older versions copied the default to each number they linked. Those follow it again.
	if s.Webhook.URL != "" {
		if _, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_device_webhooks WHERE webhook_url = ?`), s.Webhook.URL); err != nil {
			return s, err
		}
	}
	if err := m.saveSetting(ctx, integrationsKey, s); err != nil {
		return s, err
	}
	slog.Info("moved the webhook, Chatwoot and n8n settings from relix.yaml to the dashboard")
	return s, nil
}

// Integrations returns a copy of the current settings.
func (m *Manager) Integrations() Integrations {
	s := m.integrations.Load().normalized()
	s.Webhook.Events = slices.Clone(s.Webhook.chosenEvents())
	return s
}

// UpdateIntegrations changes the settings, saves them and uses them from the next message on.
// Only parts that change have to be valid, so one broken part doesn't block the others.
func (m *Manager) UpdateIntegrations(ctx context.Context, change func(*Integrations)) error {
	m.integrationsMu.Lock()
	defer m.integrationsMu.Unlock()
	old := m.Integrations()
	s := m.Integrations()
	change(&s)
	s = s.normalized()
	if w, o := s.Webhook, old.Webhook; w.URL != o.URL || w.Template != o.Template || !slices.Equal(w.Events, o.Events) {
		if err := w.validate(); err != nil {
			return err
		}
	}
	if s.Chatwoot != old.Chatwoot {
		if err := s.Chatwoot.validate(); err != nil {
			return err
		}
	}
	if s.N8n != old.N8n {
		if err := s.N8n.validate(); err != nil {
			return err
		}
	}
	if err := m.saveSetting(ctx, integrationsKey, s); err != nil {
		return err
	}
	m.integrations.Store(newIntegrations(s))
	return nil
}

// loadSetting reads a value that saveSetting stored, and reports whether there is one.
func (m *Manager) loadSetting(ctx context.Context, name string, value any) (bool, error) {
	var data string
	err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT value FROM relix_settings WHERE name = ?`), name).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(data), value)
}

func (m *Manager) saveSetting(ctx context.Context, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_settings (name, value) VALUES (?, ?)
		ON CONFLICT (name) DO UPDATE SET value = excluded.value`), name, string(data))
	return err
}
