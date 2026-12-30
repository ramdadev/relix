package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Replier calls an AI backend and returns a text response.
// Two modes:
//   - "anthropic"  — Anthropic Messages API
//   - "openai"     — OpenAI-compatible chat completions; set BaseURL to use
//     any compatible endpoint: Groq, Together, Mistral, Fireworks,
//     Ollama, LM Studio, or any self-hosted model server.
type Replier struct {
	provider     string
	apiKey       string
	model        string
	systemPrompt string
	baseURL      string
	headers      map[string]string
	maxTokens    int
	client       *http.Client
}

func New(provider, apiKey, model, systemPrompt, baseURL string, headers map[string]string, maxTokens int) *Replier {
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	if baseURL == "" && provider != "anthropic" {
		baseURL = "https://api.openai.com/v1"
	}
	return &Replier{
		provider:     provider,
		apiKey:       apiKey,
		model:        model,
		systemPrompt: systemPrompt,
		baseURL:      baseURL,
		headers:      headers,
		maxTokens:    maxTokens,
		client:       &http.Client{Timeout: 2 * time.Minute},
	}
}

// WithPrompt returns a copy that uses another system prompt.
func (r *Replier) WithPrompt(prompt string) *Replier {
	c := *r
	c.systemPrompt = prompt
	return &c
}

// Turn represents one message exchange in a conversation.
type Turn struct {
	Role    string // "user" or "assistant"
	Content string
}

// Reply calls the configured AI backend and returns the generated text.
// history contains prior turns (oldest first); the current user message is the last user turn.
func (r *Replier) Reply(ctx context.Context, history []Turn) (string, error) {
	switch r.provider {
	case "anthropic":
		return r.anthropic(ctx, history)
	default:
		return r.openai(ctx, history)
	}
}

// addHeaders injects user-configured extra headers onto every outgoing request.
func (r *Replier) addHeaders(req *http.Request) {
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
}

// ─── Anthropic ────────────────────────────────────────────────────────────────

type anthropicReq struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	System    string             `json:"system,omitempty"`
	Messages  []anthropicMessage `json:"messages"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicResp struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
}

func (r *Replier) anthropic(ctx context.Context, history []Turn) (string, error) {
	msgs := make([]anthropicMessage, 0, len(history))
	for _, t := range history {
		msgs = append(msgs, anthropicMessage{Role: t.Role, Content: t.Content})
	}
	body, _ := json.Marshal(anthropicReq{
		Model:     r.model,
		MaxTokens: r.maxTokens,
		System:    r.systemPrompt,
		Messages:  msgs,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", r.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	r.addHeaders(req)

	var out anthropicResp
	if err := r.do(req, &out); err != nil {
		return "", err
	}
	if out.StopReason == "refusal" {
		return "", errors.New("the model declined to answer")
	}
	var text strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	return finished(text.String(), out.StopReason == "max_tokens")
}

// ─── OpenAI-compatible ────────────────────────────────────────────────────────

type openaiReq struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens"`
	Messages  []openaiMessage `json:"messages"`
}

type openaiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openaiResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

func (r *Replier) openai(ctx context.Context, history []Turn) (string, error) {
	messages := make([]openaiMessage, 0, len(history)+1)
	if r.systemPrompt != "" {
		messages = append(messages, openaiMessage{Role: "system", Content: r.systemPrompt})
	}
	for _, t := range history {
		messages = append(messages, openaiMessage{Role: t.Role, Content: t.Content})
	}

	body, _ := json.Marshal(openaiReq{
		Model:     r.model,
		MaxTokens: r.maxTokens,
		Messages:  messages,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("content-type", "application/json")
	if r.apiKey != "" {
		req.Header.Set("authorization", "Bearer "+r.apiKey)
	}
	r.addHeaders(req)

	var out openaiResp
	if err := r.do(req, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("the AI service sent no reply")
	}
	choice := out.Choices[0]
	return finished(choice.Message.Content, choice.FinishReason == "length")
}

// ─── Shared ───────────────────────────────────────────────────────────────────

// do sends the request and decodes the answer, or returns the service's own error message.
func (r *Replier) do(req *http.Request, out any) error {
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the AI service answered %d: %s", resp.StatusCode, errorMessage(body))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("the AI service sent an unexpected answer: %w", err)
	}
	return nil
}

// errorMessage finds the message in {"error": {"message": "…"}} or {"error": "…"}.
func errorMessage(body []byte) string {
	var wrapped struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &wrapped) == nil && len(wrapped.Error) > 0 {
		var detail struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(wrapped.Error, &detail) == nil && detail.Message != "" {
			return detail.Message
		}
		var text string
		if json.Unmarshal(wrapped.Error, &text) == nil && text != "" {
			return text
		}
	}
	text := strings.TrimSpace(string(body))
	if runes := []rune(text); len(runes) > 200 {
		text = string(runes[:200]) + "…"
	}
	return text
}

// finished checks that there is something to send. Models that think first can spend
// every token on that.
func finished(text string, outOfTokens bool) (string, error) {
	text = strings.TrimSpace(text)
	if text != "" {
		return text, nil
	}
	if outOfTokens {
		return "", errors.New("the model used up max_tokens before it answered; raise the limit")
	}
	return "", errors.New("the model sent an empty reply")
}
