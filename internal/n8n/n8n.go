package n8n

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

// Client posts incoming WhatsApp messages to an n8n webhook in the WhatsApp
// Business API format expected by n8n's WhatsApp trigger node.
type Client struct {
	webhookURL string
	apiKey     string
	http       *http.Client
}

// New creates an n8n client. webhookURL is the full n8n webhook URL.
// apiKey is optional — when non-empty it is sent as the X-N8N-API-KEY header.
func New(webhookURL, apiKey string) *Client {
	return &Client{
		webhookURL: webhookURL,
		apiKey:     apiKey,
		http:       &http.Client{},
	}
}

// Send posts a message to the n8n webhook in WhatsApp Business API format.
func (c *Client) Send(ctx context.Context, from, pushName, messageID, message string, ts time.Time) error {
	payload := map[string]interface{}{
		"object": "whatsapp_business_account",
		"entry": []map[string]interface{}{
			{
				"changes": []map[string]interface{}{
					{
						"value": map[string]interface{}{
							"messages": []map[string]interface{}{
								{
									"from":      from,
									"id":        messageID,
									"timestamp": strconv.FormatInt(ts.Unix(), 10),
									"text":      map[string]string{"body": message},
									"type":      "text",
								},
							},
							"contacts": []map[string]interface{}{
								{
									"profile": map[string]string{"name": pushName},
									"wa_id":   from,
								},
							},
						},
						"field": "messages",
					},
				},
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("n8n marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("X-N8N-API-KEY", c.apiKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		slog.Warn("n8n: webhook request failed", "err", err)
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("n8n webhook: status %d", resp.StatusCode)
	}
	return nil
}
