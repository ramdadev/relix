package whatsapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/ai"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

const aiSettingsKey = "ai_reply"

// AISettings controls the automatic replies. It is stored as JSON in relix_settings once
// changed through the API; until then it comes from ai_reply in relix.yaml.
type AISettings struct {
	Enabled      bool              `json:"enabled"`
	Provider     string            `json:"provider"` // "anthropic" or "openai" (any compatible API)
	APIKey       string            `json:"api_key"`
	Model        string            `json:"model"`
	BaseURL      string            `json:"base_url"` // openai only; empty = OpenAI itself
	Headers      map[string]string `json:"headers"`
	SystemPrompt string            `json:"system_prompt"`
	MaxTokens    int               `json:"max_tokens"`
	SkipGroups   bool              `json:"skip_groups"`
	MaxHistory   int               `json:"max_history"` // messages remembered per chat
	HistoryTTL   int               `json:"history_ttl"` // seconds of silence before a chat is forgotten
	// Numbers that never answer. New numbers are not listed, so they follow Enabled.
	DisabledDevices []string `json:"disabled_devices"`
}

// AIStatus tells what happened to replies since the server started.
type AIStatus struct {
	Replies     int        `json:"replies"`
	LastReplyAt *time.Time `json:"last_reply_at,omitempty"`
	LastError   string     `json:"last_error,omitempty"` // cleared by the next reply that works
	LastErrorAt *time.Time `json:"last_error_at,omitempty"`
}

// InvalidAISettings explains why settings were refused.
type InvalidAISettings string

func (e InvalidAISettings) Error() string { return string(e) }

func aiSettingsFromConfig(cfg config.AIConfig) AISettings {
	if cfg.Provider == "" {
		return AISettings{SkipGroups: true}.normalized()
	}
	return AISettings{
		Enabled:      true,
		Provider:     cfg.Provider,
		APIKey:       cfg.APIKey,
		Model:        cfg.Model,
		BaseURL:      cfg.BaseURL,
		Headers:      cfg.Headers,
		SystemPrompt: cfg.SystemPrompt,
		MaxTokens:    cfg.MaxTokens,
		SkipGroups:   cfg.SkipGroups,
		MaxHistory:   cfg.MaxHistory,
		HistoryTTL:   cfg.HistoryTTL,
	}.normalized()
}

// normalized trims the values and fills in defaults.
func (s AISettings) normalized() AISettings {
	s.Provider = strings.ToLower(strings.TrimSpace(s.Provider))
	if s.Provider != "" && s.Provider != "anthropic" {
		s.Provider = "openai"
	}
	s.APIKey = strings.TrimSpace(s.APIKey)
	s.Model = strings.TrimSpace(s.Model)
	s.BaseURL = strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	if s.MaxTokens <= 0 {
		s.MaxTokens = 1024
		if s.Provider == "anthropic" {
			s.MaxTokens = 4096 // current Claude models think first, which counts towards the limit
		}
	}
	if s.MaxHistory <= 0 {
		s.MaxHistory = 20
	}
	if s.HistoryTTL <= 0 {
		s.HistoryTTL = 3600
	}
	s.Headers = maps.Clone(s.Headers)
	s.DisabledDevices = append([]string{}, s.DisabledDevices...)
	return s
}

// Validate reports what is missing before the settings can produce a reply.
func (s AISettings) Validate() error {
	if s.BaseURL != "" {
		u, err := url.Parse(s.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return InvalidAISettings("base_url must start with http:// or https://")
		}
	}
	switch {
	case s.Provider == "":
		return InvalidAISettings("provider required")
	case s.Model == "":
		return InvalidAISettings("model required")
	case s.APIKey == "" && len(s.Headers) == 0 && (s.Provider == "anthropic" || s.BaseURL == ""):
		return InvalidAISettings("api_key required") // a self-hosted model may not need one
	}
	return nil
}

func (s AISettings) replier() *ai.Replier {
	return ai.New(s.Provider, s.APIKey, s.Model, s.SystemPrompt, s.BaseURL, s.Headers, s.MaxTokens)
}

// answers reports whether a message to this number in this chat gets a reply.
// Status updates and channels never do.
func (s AISettings) answers(deviceID string, chat types.JID) bool {
	if !s.Enabled || slices.Contains(s.DisabledDevices, deviceID) {
		return false
	}
	switch chat.Server {
	case types.DefaultUserServer, types.HiddenUserServer:
		return true
	case types.GroupServer:
		return !s.SkipGroups
	}
	return false
}

// initAI loads the settings: the ones saved through the API, or else relix.yaml.
func (m *Manager) initAI(ctx context.Context, cfg config.AIConfig) error {
	m.aiConfig = aiSettingsFromConfig(cfg)
	m.useAISettings(m.aiConfig, false)

	var data string
	err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT value FROM relix_settings WHERE name = ?`), aiSettingsKey).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var saved AISettings
	if err := json.Unmarshal([]byte(data), &saved); err != nil {
		slog.Warn("saved AI settings are unreadable, using relix.yaml", "err", err)
		return nil
	}
	if cfg.Provider != "" {
		slog.Info("AI settings from the dashboard replace ai_reply in relix.yaml")
	}
	m.useAISettings(saved.normalized(), true)
	return nil
}

func (m *Manager) useAISettings(s AISettings, saved bool) {
	m.aiMu.Lock()
	defer m.aiMu.Unlock()
	m.ai, m.aiSaved, m.aiReplier = s, saved, s.replier()
}

// AISettings returns a copy of the current settings, and whether they were saved
// through the API rather than read from relix.yaml.
func (m *Manager) AISettings() (settings AISettings, saved bool) {
	m.aiMu.RLock()
	defer m.aiMu.RUnlock()
	return m.ai.normalized(), m.aiSaved
}

func (m *Manager) AIStatus() AIStatus {
	m.aiMu.RLock()
	defer m.aiMu.RUnlock()
	return m.aiStatus
}

// HasAIConfig reports whether relix.yaml sets up AI replies.
func (m *Manager) HasAIConfig() bool { return m.aiConfig.Provider != "" }

// UpdateAISettings changes the settings, saves them and uses them from the next message on.
func (m *Manager) UpdateAISettings(ctx context.Context, change func(*AISettings)) error {
	m.aiSaveMu.Lock()
	defer m.aiSaveMu.Unlock()
	s, _ := m.AISettings()
	change(&s)
	s = s.normalized()
	if s.Enabled || s.BaseURL != "" {
		if err := s.Validate(); err != nil {
			return err
		}
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if _, err := m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_settings (name, value) VALUES (?, ?)
		ON CONFLICT (name) DO UPDATE SET value = excluded.value`), aiSettingsKey, string(data)); err != nil {
		return err
	}
	m.useAISettings(s, true)
	return nil
}

// ResetAISettings forgets the saved settings and goes back to relix.yaml.
func (m *Manager) ResetAISettings(ctx context.Context) error {
	m.aiSaveMu.Lock()
	defer m.aiSaveMu.Unlock()
	if _, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_settings WHERE name = ?`), aiSettingsKey); err != nil {
		return err
	}
	m.useAISettings(m.aiConfig, false)
	return nil
}

// TryAI answers a conversation with the given settings, without WhatsApp being involved.
func (m *Manager) TryAI(ctx context.Context, s AISettings, turns []ai.Turn) (string, error) {
	s = s.normalized()
	if err := s.Validate(); err != nil {
		return "", err
	}
	return s.replier().Reply(ctx, turns)
}

// replyWithAI answers an incoming text message when the settings say so.
func (m *Manager) replyWithAI(d *device, chat, sender types.JID, id, text string) {
	ctx := context.Background()
	reply, err := m.aiAnswer(ctx, d, chat, sender, id, text)
	if err == nil && reply == "" {
		return
	}
	if err == nil {
		_, err = d.send(ctx, chat, &waE2E.Message{Conversation: proto.String(reply)})
	}

	now := time.Now()
	m.aiMu.Lock()
	defer m.aiMu.Unlock()
	if err != nil {
		slog.Warn("ai reply failed", "device", d.id, "err", err)
		m.aiStatus.LastError, m.aiStatus.LastErrorAt = err.Error(), &now
		return
	}
	m.aiStatus.Replies++
	m.aiStatus.LastReplyAt = &now
	m.aiStatus.LastError, m.aiStatus.LastErrorAt = "", nil
}

// aiAnswer returns the reply to a message, or "" when it shouldn't get one. A private chat
// continues from its stored messages. In a group each person has their own history, in memory.
func (m *Manager) aiAnswer(ctx context.Context, d *device, chat, sender types.JID, id, text string) (string, error) {
	m.aiMu.RLock()
	s, replier := m.ai, m.aiReplier
	m.aiMu.RUnlock()
	if !s.answers(d.id, chat) {
		return "", nil
	}

	if chat.Server != types.GroupServer {
		turns, err := m.recentTurns(ctx, d.number(), chat.String(), id, s.MaxHistory, time.Duration(s.HistoryTTL)*time.Second)
		if err != nil {
			slog.Warn("reading the conversation failed, answering without it", "device", d.id, "err", err)
		}
		if err != nil || len(turns) == 0 {
			turns = []ai.Turn{{Role: "user", Content: text}}
		}
		return replier.Reply(ctx, turns)
	}

	key := chat.String() + "|" + sender.User
	d.histMu.Lock()
	if d.history == nil {
		d.history = make(map[string]*chatHistory)
	}
	h := d.history[key]
	if h == nil || time.Since(h.lastActive) > time.Duration(s.HistoryTTL)*time.Second {
		h = &chatHistory{}
		d.history[key] = h
	}
	h.add(ai.Turn{Role: "user", Content: text}, s.MaxHistory)
	turns := slices.Clone(h.turns)
	d.histMu.Unlock()

	reply, err := replier.Reply(ctx, turns)
	if err != nil {
		return "", err
	}

	d.histMu.Lock()
	h.add(ai.Turn{Role: "assistant", Content: reply}, s.MaxHistory)
	d.histMu.Unlock()
	return reply, nil
}

// add appends a turn and drops the oldest ones over the limit. What remains starts with
// a user turn, because providers refuse a conversation that opens with the assistant.
func (h *chatHistory) add(turn ai.Turn, limit int) {
	h.turns = append(h.turns, turn)
	h.lastActive = time.Now()
	if extra := len(h.turns) - limit; extra > 0 {
		h.turns = h.turns[extra:]
	}
	for len(h.turns) > 0 && h.turns[0].Role == "assistant" {
		h.turns = h.turns[1:]
	}
}
