package server

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/matramdans/relix/internal/ai"
	"github.com/matramdans/relix/internal/whatsapp"
)

// aiState is what the API tells about AI replies. It never contains the API key or header values.
type aiState struct {
	whatsapp.AISettings
	APIKey    *struct{} `json:"api_key,omitempty"` // hides the embedded field
	Headers   []string  `json:"headers"`           // names only
	APIKeySet bool      `json:"api_key_set"`
	Source    string    `json:"source"`     // "dashboard" once saved through the API, else "config"
	HasConfig bool      `json:"has_config"` // relix.yaml has settings to go back to

	Status whatsapp.AIStatus `json:"status"`
}

// aiChange holds the settings to change; fields left out keep their value.
type aiChange struct {
	Enabled         *bool             `json:"enabled"`
	Provider        *string           `json:"provider"`
	APIKey          *string           `json:"api_key"`
	Model           *string           `json:"model"`
	BaseURL         *string           `json:"base_url"`
	Headers         map[string]string `json:"headers"`
	SystemPrompt    *string           `json:"system_prompt"`
	MaxTokens       *int              `json:"max_tokens"`
	SkipGroups      *bool             `json:"skip_groups"`
	MaxHistory      *int              `json:"max_history"`
	HistoryTTL      *int              `json:"history_ttl"`
	DisabledDevices []string          `json:"disabled_devices"`
}

func set[T any](target *T, value *T) {
	if value != nil {
		*target = *value
	}
}

func sameURL(a, b string) bool {
	return strings.TrimRight(strings.TrimSpace(a), "/") == strings.TrimRight(strings.TrimSpace(b), "/")
}

func (c aiChange) apply(s *whatsapp.AISettings) {
	// A key belongs to one service, so it is never sent to another one.
	if (c.Provider != nil && *c.Provider != s.Provider) || (c.BaseURL != nil && !sameURL(*c.BaseURL, s.BaseURL)) {
		s.APIKey, s.Headers = "", nil
	}
	if c.Provider != nil && *c.Provider != s.Provider {
		s.MaxTokens = 0 // the default depends on the provider
	}
	set(&s.Enabled, c.Enabled)
	set(&s.Provider, c.Provider)
	set(&s.APIKey, c.APIKey)
	set(&s.Model, c.Model)
	set(&s.BaseURL, c.BaseURL)
	set(&s.SystemPrompt, c.SystemPrompt)
	set(&s.MaxTokens, c.MaxTokens)
	set(&s.SkipGroups, c.SkipGroups)
	set(&s.MaxHistory, c.MaxHistory)
	set(&s.HistoryTTL, c.HistoryTTL)
	if c.Headers != nil {
		s.Headers = c.Headers
	}
	if c.DisabledDevices != nil {
		s.DisabledDevices = c.DisabledDevices
	}
}

func (h *handler) getAI(w http.ResponseWriter, r *http.Request) {
	settings, saved := h.mgr.AISettings()
	state := aiState{
		AISettings: settings,
		Headers:    slices.Sorted(maps.Keys(settings.Headers)),
		APIKeySet:  settings.APIKey != "",
		Source:     "config",
		HasConfig:  h.mgr.HasAIConfig(),
		Status:     h.mgr.AIStatus(),
	}
	if state.Headers == nil {
		state.Headers = []string{}
	}
	if saved {
		state.Source = "dashboard"
	}
	jsonOK(w, state)
}

func (h *handler) setAI(w http.ResponseWriter, r *http.Request) {
	var change aiChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&change); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if err := h.mgr.UpdateAISettings(r.Context(), change.apply); err != nil {
		aiFailed(w, err, http.StatusInternalServerError)
		return
	}
	h.getAI(w, r)
}

func (h *handler) resetAI(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.ResetAISettings(r.Context()); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.getAI(w, r)
}

// testAI answers a conversation, optionally with settings that aren't saved yet.
func (h *handler) testAI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Settings aiChange `json:"settings"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	turns := make([]ai.Turn, 0, len(body.Messages))
	for _, m := range body.Messages {
		if (m.Role != "user" && m.Role != "assistant") || m.Content == "" {
			jsonError(w, "each message needs content and a role of user or assistant", http.StatusBadRequest)
			return
		}
		turns = append(turns, ai.Turn{Role: m.Role, Content: m.Content})
	}
	if len(turns) == 0 || turns[0].Role != "user" || turns[len(turns)-1].Role != "user" {
		jsonError(w, "messages must start and end with a user message", http.StatusBadRequest)
		return
	}

	settings, _ := h.mgr.AISettings()
	body.Settings.apply(&settings)
	start := time.Now()
	reply, err := h.mgr.TryAI(r.Context(), settings, turns)
	if err != nil {
		aiFailed(w, err, http.StatusBadGateway)
		return
	}
	jsonOK(w, map[string]any{"reply": reply, "ms": time.Since(start).Milliseconds()})
}

func aiFailed(w http.ResponseWriter, err error, code int) {
	var invalid whatsapp.InvalidAISettings
	if errors.As(err, &invalid) {
		code = http.StatusBadRequest
	}
	jsonError(w, err.Error(), code)
}
