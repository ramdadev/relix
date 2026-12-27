package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// Replier calls an AI API and returns a text response.
type Replier struct {
	provider     string
	apiKey       string
	model        string
	systemPrompt string
	baseURL      string
	maxTokens    int
	client       *http.Client
}

func New(provider, apiKey, model, systemPrompt, baseURL string, maxTokens int) *Replier {
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	if baseURL == "" && provider == "openai" {
		baseURL = "https://api.openai.com/v1"
	}
	return &Replier{
		provider:     provider,
		apiKey:       apiKey,
		model:        model,
		systemPrompt: systemPrompt,
		baseURL:      baseURL,
		maxTokens:    maxTokens,
		client:       &http.Client{},
	}
}

func (r *Replier) Reply(ctx context.Context, userMessage string) (string, error) {
	switch r.provider {
	case "anthropic":
		return r.anthropic(ctx, userMessage)
	default:
		return r.openai(ctx, userMessage)
	}
}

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
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (r *Replier) anthropic(ctx context.Context, userMessage string) (string, error) {
	body, _ := json.Marshal(anthropicReq{
		Model:     r.model,
		MaxTokens: r.maxTokens,
		System:    r.systemPrompt,
		Messages:  []anthropicMessage{{Role: "user", Content: userMessage}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", r.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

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
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (r *Replier) openai(ctx context.Context, userMessage string) (string, error) {
	messages := []openaiMessage{}
	if r.systemPrompt != "" {
		messages = append(messages, openaiMessage{Role: "system", Content: r.systemPrompt})
	}
	messages = append(messages, openaiMessage{Role: "user", Content: userMessage})

	body, _ := json.Marshal(openaiReq{
		Model:     r.model,
		MaxTokens: r.maxTokens,
		Messages:  messages,
	})
	url := r.baseURL + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("authorization", "Bearer "+r.apiKey)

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
