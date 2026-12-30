package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestIntegrations(t *testing.T) {
	c, _ := newClient(t, "global")
	const path = "/api/integrations"
	c.do("GET", path, "", http.StatusUnauthorized)
	c.do("PUT", path, `{}`, http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")

	want := func(body string, parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(body, part) {
				t.Errorf("%s is missing in %s", part, body)
			}
		}
	}
	body := c.do("PUT", path, `{"webhook":{"url":"https://example.com/hook","secret":"hide-me","events":["message"]},
		"chatwoot":{"url":"https://chat.example.com","api_key":"hide-me","account_id":1,"inbox_id":2},
		"n8n":{"webhook_url":"https://n8n.example.com","api_key":"hide-me"}}`, http.StatusOK)
	want(body, `"secret_set":true`, `"events":["message"]`, `"account_id":1`)
	if strings.Contains(body, "hide-me") {
		t.Errorf("a secret is in %s", body)
	}

	// What is left out stays, but a key doesn't move along to another server.
	c.do("PUT", path, `{"chatwoot":{"url":"https://elsewhere.example.com"}}`, http.StatusBadRequest)
	want(c.do("PUT", path, `{"webhook":{"events":[]},"n8n":{"webhook_url":"https://elsewhere.example.com"}}`, http.StatusOK),
		`"url":"https://example.com/hook","secret_set":true,"events":["message","presence"]`, `"webhook_url":"https://elsewhere.example.com","api_key_set":false`, `"url":"https://chat.example.com","api_key_set":true`)
	want(c.do("PUT", path, `{"webhook":{"url":"","secret":""},"chatwoot":{"url":""}}`, http.StatusOK),
		`"url":"","secret_set":false`, `"url":"","api_key_set":false,"account_id":0`)
	c.do("PUT", path, `{"webhook":{"url":"ftp://example.com"}}`, http.StatusBadRequest)

	const preview = path + "/webhook/preview"
	want(c.do("POST", preview, `{"event":"receipt","template":"{{.Status}} {{json .MessageIDs}}"}`, http.StatusOK), `"body":"read [`, `"MessageIDs"`)
	c.do("POST", preview, `{"event":"receipt","template":"{{.Nope}}"}`, http.StatusBadRequest)
	c.header.Del("X-API-Key")
	c.do("POST", preview, `{"event":"receipt"}`, http.StatusUnauthorized)
}
