package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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
		client:       &http.Client{},
	}
}

// Reply calls the configured AI backend and returns the generated text.
// from is the sender's phone number; isGroup indicates a group chat.
func (r *Replier) Reply(ctx context.Context, from string, isGroup bool, msg string) (string, error) {
	switch r.provider {
	case "anthropic":
		return r.anthropic(ctx, msg)
	default: // "openai" or any openai-compatible
		return r.openai(ctx, msg)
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
	Error *struct{ Message string `json:"message"` } `json:"error"`
}

func (r *Replier) anthropic(ctx context.Context, msg string) (string, error) {
	body, _ := json.Marshal(anthropicReq{
		Model:     r.model,
		MaxTokens: r.maxTokens,
		System:    r.systemPrompt,
		Messages:  []anthropicMessage{{Role: "user", Content: msg}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", r.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	r.addHeaders(req)

	resp, err := r.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var out anthropicResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.Error != nil {
		return "", fmt.Errorf("anthropic: %s", out.Error.Message)
	}
	for _, c := range out.Content {
		if c.Type == "text" {
			return c.Text, nil
		}
	}
	return "", fmt.Errorf("anthropic: no text in response")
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
	} `json:"choices"`
	Error *struct{ Message string `json:"message"` } `json:"error"`
}

func (r *Replier) openai(ctx context.Context, msg string) (string, error) {
	messages := make([]openaiMessage, 0, 2)
	if r.systemPrompt != "" {
		messages = append(messages, openaiMessage{Role: "system", Content: r.systemPrompt})
	}
	messages = append(messages, openaiMessage{Role: "user", Content: msg})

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

	resp, err := r.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var out openaiResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.Error != nil {
		return "", fmt.Errorf("openai: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("openai: no choices in response")
	}
	return out.Choices[0].Message.Content, nil
}
