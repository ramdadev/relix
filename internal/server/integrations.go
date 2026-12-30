package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/matramdans/relix/internal/whatsapp"
)

// integrationsState is what the API tells about integrations. It never contains keys or the secret.
// The webhook path for Chatwoot is secret too, but has to be entered there.
type integrationsState struct {
	Webhook struct {
		URL       string   `json:"url"`
		SecretSet bool     `json:"secret_set"`
		Events    []string `json:"events"`
		Template  string   `json:"template"`
	} `json:"webhook"`
	Chatwoot struct {
		URL       string `json:"url"`
		APIKeySet bool   `json:"api_key_set"`
		AccountID int    `json:"account_id"`
		InboxID   int    `json:"inbox_id"`

		SkipGroups  bool                    `json:"skip_groups"`
		PauseAI     bool                    `json:"pause_ai"`
		WebhookPath string                  `json:"webhook_path"`
		Status      whatsapp.ChatwootStatus `json:"status"`
	} `json:"chatwoot"`
	N8n struct {
		WebhookURL string `json:"webhook_url"`
		APIKeySet  bool   `json:"api_key_set"`
	} `json:"n8n"`
}

// integrationsChange holds the settings to change; fields left out keep their value.
type integrationsChange struct {
	Webhook struct {
		URL      *string   `json:"url"`
		Secret   *string   `json:"secret"`
		Events   *[]string `json:"events"`
		Template *string   `json:"template"`
	} `json:"webhook"`
	Chatwoot struct {
		URL       *string `json:"url"`
		APIKey    *string `json:"api_key"`
		AccountID *int    `json:"account_id"`
		InboxID   *int    `json:"inbox_id"`

		SkipGroups *bool `json:"skip_groups"`
		PauseAI    *bool `json:"pause_ai"`
	} `json:"chatwoot"`
	N8n struct {
		WebhookURL *string `json:"webhook_url"`
		APIKey     *string `json:"api_key"`
	} `json:"n8n"`
}

func (c integrationsChange) apply(s *whatsapp.Integrations) {
	set(&s.Webhook.URL, c.Webhook.URL)
	set(&s.Webhook.Secret, c.Webhook.Secret)
	set(&s.Webhook.Events, c.Webhook.Events)
	set(&s.Webhook.Template, c.Webhook.Template)

	// A key belongs to one server, so it is never sent to another one.
	if c.Chatwoot.URL != nil && !sameURL(*c.Chatwoot.URL, s.Chatwoot.URL) {
		s.Chatwoot.APIKey, s.Chatwoot.WebhookToken = "", ""
	}
	set(&s.Chatwoot.URL, c.Chatwoot.URL)
	set(&s.Chatwoot.APIKey, c.Chatwoot.APIKey)
	set(&s.Chatwoot.AccountID, c.Chatwoot.AccountID)
	set(&s.Chatwoot.InboxID, c.Chatwoot.InboxID)
	set(&s.Chatwoot.SkipGroups, c.Chatwoot.SkipGroups)
	set(&s.Chatwoot.PauseAI, c.Chatwoot.PauseAI)

	if c.N8n.WebhookURL != nil && !sameURL(*c.N8n.WebhookURL, s.N8n.WebhookURL) {
		s.N8n.APIKey = ""
	}
	set(&s.N8n.WebhookURL, c.N8n.WebhookURL)
	set(&s.N8n.APIKey, c.N8n.APIKey)
}

func (h *handler) getIntegrations(w http.ResponseWriter, r *http.Request) {
	s := h.mgr.Integrations()
	var state integrationsState
	state.Webhook.URL = s.Webhook.URL
	state.Webhook.SecretSet = s.Webhook.Secret != ""
	state.Webhook.Events = s.Webhook.Events
	state.Webhook.Template = s.Webhook.Template
	state.Chatwoot.URL = s.Chatwoot.URL
	state.Chatwoot.APIKeySet = s.Chatwoot.APIKey != ""
	state.Chatwoot.AccountID = s.Chatwoot.AccountID
	state.Chatwoot.InboxID = s.Chatwoot.InboxID
	state.Chatwoot.SkipGroups = s.Chatwoot.SkipGroups
	state.Chatwoot.PauseAI = s.Chatwoot.PauseAI
	if s.Chatwoot.URL != "" {
		state.Chatwoot.WebhookPath = "/api/chatwoot/webhook/" + s.Chatwoot.WebhookToken
		state.Chatwoot.Status = h.mgr.ChatwootStatus()
	}
	state.N8n.WebhookURL = s.N8n.WebhookURL
	state.N8n.APIKeySet = s.N8n.APIKey != ""
	jsonOK(w, state)
}

func (h *handler) setIntegrations(w http.ResponseWriter, r *http.Request) {
	var change integrationsChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&change); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if err := h.mgr.UpdateIntegrations(r.Context(), change.apply); err != nil {
		code := http.StatusInternalServerError
		var invalid whatsapp.InvalidIntegrations
		if errors.As(err, &invalid) {
			code = http.StatusBadRequest
		}
		jsonError(w, err.Error(), code)
		return
	}
	h.getIntegrations(w, r)
}

func (h *handler) previewWebhook(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Template string `json:"template"`
		Event    string `json:"event"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	preview, err := whatsapp.PreviewWebhook(req.Template, req.Event)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	jsonOK(w, preview)
}

// chatwootWebhook gets what happens in the Chatwoot inbox. The token in the address is the only key.
func (h *handler) chatwootWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err == nil {
		err = h.mgr.ChatwootWebhook(r.PathValue("token"), body)
	}
	switch {
	case errors.Is(err, whatsapp.ErrChatwootToken):
		jsonError(w, "not found", http.StatusNotFound)
	case err != nil:
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
	default:
		jsonOK(w, map[string]string{"status": "ok"})
	}
}
