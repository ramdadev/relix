package whatsapp

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"math/rand/v2"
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

const (
	aiSettingsKey     = "ai_reply"
	defaultReplyDelay = 3
	maxReplyDelay     = 300
)

// AISettings controls the automatic replies. It is stored as JSON in relix_settings.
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
	ReplyDelay   int               `json:"reply_delay"` // seconds before a reply; the actual wait is up to twice that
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
		return AISettings{SkipGroups: true, ReplyDelay: cfg.ReplyDelay}.normalized()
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
		ReplyDelay:   cfg.ReplyDelay,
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
	s.ReplyDelay = min(max(s.ReplyDelay, 0), maxReplyDelay)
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
func (s AISettings) answers(deviceID string, chat types.JID, reply string) bool {
	if !s.Enabled || reply == AIReplyNever || slices.Contains(s.DisabledDevices, deviceID) {
		return false
	}
	switch chat.Server {
	case types.DefaultUserServer, types.HiddenUserServer:
		return true
	case types.GroupServer:
		return !s.SkipGroups || reply == AIReplyAlways
	}
	return false
}

// initAI loads the saved settings. The first time, it takes them over from relix.yaml.
func (m *Manager) initAI(ctx context.Context, cfg config.AIConfig) error {
	s := AISettings{ReplyDelay: defaultReplyDelay} // for settings from before there was a delay
	found, err := m.loadSetting(ctx, aiSettingsKey, &s)
	if err != nil {
		return fmt.Errorf("saved AI settings: %w", err)
	}
	if !found {
		s = aiSettingsFromConfig(cfg)
		if cfg.Provider != "" {
			if err := m.saveSetting(ctx, aiSettingsKey, s); err != nil {
				return err
			}
			slog.Info("moved the AI settings from relix.yaml to the dashboard")
		}
	}
	m.useAISettings(s.normalized())
	return nil
}

func (m *Manager) useAISettings(s AISettings) {
	m.aiMu.Lock()
	defer m.aiMu.Unlock()
	m.ai, m.aiReplier = s, s.replier()
}

// AISettings returns a copy of the current settings.
func (m *Manager) AISettings() AISettings {
	m.aiMu.RLock()
	defer m.aiMu.RUnlock()
	return m.ai.normalized()
}

func (m *Manager) AIStatus() AIStatus {
	m.aiMu.RLock()
	defer m.aiMu.RUnlock()
	return m.aiStatus
}

// UpdateAISettings changes the settings, saves them and uses them from the next message on.
func (m *Manager) UpdateAISettings(ctx context.Context, change func(*AISettings)) error {
	m.aiSaveMu.Lock()
	defer m.aiSaveMu.Unlock()
	s := m.AISettings()
	change(&s)
	s = s.normalized()
	if s.Enabled || s.BaseURL != "" {
		if err := s.Validate(); err != nil {
			return err
		}
	}
	if err := m.saveSetting(ctx, aiSettingsKey, s); err != nil {
		return err
	}
	m.useAISettings(s)
	return nil
}

// ResetAISettings turns the replies off and forgets the settings, including the key.
func (m *Manager) ResetAISettings(ctx context.Context) error {
	return m.UpdateAISettings(ctx, func(s *AISettings) {
		*s = AISettings{SkipGroups: true, ReplyDelay: defaultReplyDelay}
	})
}

// TryAI answers a conversation with the given settings and the skills for all chats, without WhatsApp being involved.
func (m *Manager) TryAI(ctx context.Context, s AISettings, turns []ai.Turn) (string, error) {
	s = s.normalized()
	if err := s.Validate(); err != nil {
		return "", err
	}
	prompt, err := m.aiPrompt(ctx, s.SystemPrompt, ChatAI{})
	if err != nil {
		return "", err
	}
	return s.replier().WithPrompt(prompt).Reply(ctx, turns)
}

// waitingReply is what one person wrote while the AI waits to answer.
type waitingReply struct{ lastID, text string }

// replyWithAI answers an incoming text message when the settings say so. It waits a little first,
// and messages that arrive in the meantime get one reply together.
func (m *Manager) replyWithAI(d *device, chat, sender types.JID, id, text string) {
	s := m.AISettings()
	if !s.Enabled {
		return
	}
	// If this can't be read, aiAnswer runs into it as well and reports it.
	own, err := m.chatAI(context.Background(), d.number(), chat.String())
	if err == nil && !s.answers(d.id, chat, own.Reply) || m.agentAnswers(context.Background(), d.number(), chat) {
		return
	}
	delay := time.Duration(s.ReplyDelay) * time.Second
	if delay > 0 {
		delay += rand.N(delay)
	}
	key := chat.String() + "|" + sender.User
	d.histMu.Lock()
	if d.waiting == nil {
		d.waiting = make(map[string]waitingReply)
	}
	d.waiting[key] = waitingReply{id, joinLines(d.waiting[key].text, text)}
	d.histMu.Unlock()

	time.AfterFunc(delay, func() {
		d.histMu.Lock()
		waiting := d.waiting[key]
		if waiting.lastID != id { // a newer message answers this one too
			d.histMu.Unlock()
			return
		}
		delete(d.waiting, key)
		d.histMu.Unlock()
		m.sendAIReply(d, chat, sender, id, waiting.text)
	})
}

func (m *Manager) sendAIReply(d *device, chat, sender types.JID, id, text string) {
	ctx := context.Background()
	if m.agentAnswers(ctx, d.number(), chat) { // since the message came
		return
	}
	reply, err := m.aiAnswer(ctx, d, chat, sender, id, text)
	if err == nil && (reply == "" || m.agentAnswers(ctx, d.number(), chat)) {
		return
	}
	if err == nil {
		msg := &waE2E.Message{Conversation: proto.String(reply)}
		if m.ownLink(ctx, d, chat, findLink(reply)) {
			msg = m.textWithPreview(ctx, reply)
		}
		_, err = d.send(ctx, chat, msg)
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

// ownLink reports whether a link comes from the instructions for the AI. Other links may have been
// put in its mouth by the person it answers, and Relix doesn't open those.
func (m *Manager) ownLink(ctx context.Context, d *device, chat types.JID, address string) bool {
	if address == "" {
		return false
	}
	own, err := m.chatAI(ctx, d.number(), chat.String())
	if err != nil {
		return false
	}
	prompt, err := m.aiPrompt(ctx, m.AISettings().SystemPrompt, own)
	return err == nil && strings.Contains(prompt, address)
}

// aiAnswer returns the reply to a message, or "" when it shouldn't get one. A private chat
// continues from its stored messages. In a group each person has their own history, in memory.
func (m *Manager) aiAnswer(ctx context.Context, d *device, chat, sender types.JID, id, text string) (string, error) {
	m.aiMu.RLock()
	s, replier := m.ai, m.aiReplier
	m.aiMu.RUnlock()
	if !s.Enabled {
		return "", nil
	}
	own, err := m.chatAI(ctx, d.number(), chat.String())
	if err != nil {
		return "", err
	}
	if !s.answers(d.id, chat, own.Reply) {
		return "", nil
	}
	prompt, err := m.aiPrompt(ctx, s.SystemPrompt, own)
	if err != nil {
		return "", err
	}
	replier = replier.WithPrompt(prompt)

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
