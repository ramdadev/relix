package chatwoot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
)

// Client posts incoming WhatsApp messages to a Chatwoot instance.
type Client struct {
	baseURL   string
	apiKey    string
	accountID int
	inboxID   int
	http      *http.Client
}

// New creates a Chatwoot client. url is the base URL of the Chatwoot instance
// (e.g. "https://chatwoot.example.com"). apiKey is the agent bot API token.
func New(baseURL, apiKey string, accountID, inboxID int) *Client {
	return &Client{
		baseURL:   baseURL,
		apiKey:    apiKey,
		accountID: accountID,
		inboxID:   inboxID,
		http:      &http.Client{},
	}
}

func (c *Client) do(req *http.Request) (*http.Response, error) {
	req.Header.Set("api_access_token", c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	return c.http.Do(req)
}

type contactPayload struct {
	ID int `json:"id"`
}

type searchResponse struct {
	Payload []contactPayload `json:"payload"`
}

// searchOrCreateContact looks up a contact by phone, creating one if not found.
// phone is the raw numeric string without leading "+".
func (c *Client) searchOrCreateContact(ctx context.Context, phone, pushName string) (int, error) {
	searchURL := fmt.Sprintf("%s/api/v1/accounts/%d/contacts/search?q=%s&include_contacts=true",
		c.baseURL, c.accountID, url.QueryEscape(phone))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL, nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	var sr searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err == nil && len(sr.Payload) > 0 {
		return sr.Payload[0].ID, nil
	}

	// Create the contact.
	body, _ := json.Marshal(map[string]string{
		"phone_number": "+" + phone,
		"name":         pushName,
	})
	createURL := fmt.Sprintf("%s/api/v1/accounts/%d/contacts", c.baseURL, c.accountID)
	req, err = http.NewRequestWithContext(ctx, http.MethodPost, createURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	resp2, err := c.do(req)
	if err != nil {
		return 0, err
	}
	defer resp2.Body.Close()

	var cr contactPayload
	if err := json.NewDecoder(resp2.Body).Decode(&cr); err != nil || cr.ID == 0 {
		if err != nil {
			return 0, fmt.Errorf("chatwoot create contact: %w", err)
		}
		return 0, fmt.Errorf("chatwoot create contact: empty id (status %d)", resp2.StatusCode)
	}
	return cr.ID, nil
}

type convPayload struct {
	ID int `json:"id"`
}

type convListResponse struct {
	Data struct {
		Payload []convPayload `json:"payload"`
	} `json:"data"`
}

// getOrCreateConversation returns the most recent open conversation for the
// contact, or creates a new one if none exists.
func (c *Client) getOrCreateConversation(ctx context.Context, contactID int) (int, error) {
	listURL := fmt.Sprintf("%s/api/v1/accounts/%d/contacts/%d/conversations",
		c.baseURL, c.accountID, contactID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	var cr convListResponse
	if err := json.NewDecoder(resp.Body).Decode(&cr); err == nil {
		for _, conv := range cr.Data.Payload {
			if conv.ID > 0 {
				return conv.ID, nil
			}
		}
	}

	// Create a new conversation.
	body, _ := json.Marshal(map[string]int{
		"inbox_id":   c.inboxID,
		"contact_id": contactID,
	})
	createURL := fmt.Sprintf("%s/api/v1/accounts/%d/conversations", c.baseURL, c.accountID)
	req, err = http.NewRequestWithContext(ctx, http.MethodPost, createURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	resp2, err := c.do(req)
	if err != nil {
		return 0, err
	}
	defer resp2.Body.Close()

	var newConv convPayload
	if err := json.NewDecoder(resp2.Body).Decode(&newConv); err != nil {
		return 0, fmt.Errorf("chatwoot create conversation: %w", err)
	}
	if newConv.ID == 0 {
		return 0, fmt.Errorf("chatwoot create conversation: empty id (status %d)", resp2.StatusCode)
	}
	return newConv.ID, nil
}

func (c *Client) postMessage(ctx context.Context, conversationID int, message string) error {
	body, _ := json.Marshal(map[string]interface{}{
		"content":      message,
		"message_type": "incoming",
		"private":      false,
	})
	msgURL := fmt.Sprintf("%s/api/v1/accounts/%d/conversations/%d/messages",
		c.baseURL, c.accountID, conversationID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, msgURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("chatwoot post message: status %d", resp.StatusCode)
	}
	return nil
}

// SendMessage finds or creates a Chatwoot contact and conversation for the
// given phone number, then posts the message text to that conversation.
func (c *Client) SendMessage(ctx context.Context, phone, pushName, message string) error {
	contactID, err := c.searchOrCreateContact(ctx, phone, pushName)
	if err != nil {
		slog.Warn("chatwoot: contact lookup/create failed", "phone", phone, "err", err)
		return err
	}

	convID, err := c.getOrCreateConversation(ctx, contactID)
	if err != nil {
		slog.Warn("chatwoot: conversation lookup/create failed", "contact_id", contactID, "err", err)
		return err
	}

	if err := c.postMessage(ctx, convID, message); err != nil {
		slog.Warn("chatwoot: post message failed", "conversation_id", convID, "err", err)
		return err
	}
	return nil
}
