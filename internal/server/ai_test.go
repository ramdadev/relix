package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAISettings(t *testing.T) {
	var key string
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("Authorization")
		if key == "Bearer bad" {
			http.Error(w, `{"error":{"message":"wrong key"}}`, http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"Hello!"}}]}`)
	}))
	defer service.Close()

	c, _ := newClient(t, "global")
	c.do("GET", "/api/ai", "", http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")

	if body := c.do("PUT", "/api/ai", `{"provider":"anthropic"}`, http.StatusOK); !strings.Contains(body, `"max_tokens":4096`) {
		t.Errorf("choosing Claude should bring its own token limit: %s", body)
	}
	c.do("PUT", "/api/ai", `{"enabled":true}`, http.StatusBadRequest)
	c.do("PUT", "/api/ai", `{"base_url":"file:///etc/passwd"}`, http.StatusBadRequest)
	body := c.do("PUT", "/api/ai", `{"enabled":true,"provider":"openai","model":"m","base_url":"`+service.URL+`","api_key":"secret-key","headers":{"X-Org":"secret-org"},"disabled_devices":["628"]}`, http.StatusOK)
	if strings.Contains(body, "secret") || !strings.Contains(body, `"api_key_set":true`) || !strings.Contains(body, `"headers":["X-Org"]`) {
		t.Errorf("settings leak a secret or miss a field: %s", body)
	}

	const question = `"messages":[{"role":"user","content":"Hi"}]`
	if body := c.do("POST", "/api/ai/test", `{`+question+`}`, http.StatusOK); !strings.Contains(body, "Hello!") || key != "Bearer secret-key" {
		t.Errorf("test reply = %s with key %q", body, key)
	}
	if body := c.do("POST", "/api/ai/test", `{"settings":{"api_key":"bad"},`+question+`}`, http.StatusBadGateway); !strings.Contains(body, "wrong key") {
		t.Errorf("test error = %s", body)
	}
	c.do("POST", "/api/ai/test", `{"messages":[{"role":"assistant","content":"Hi"}]}`, http.StatusBadRequest)

	if body := c.do("PUT", "/api/ai", `{"base_url":"`+service.URL+`/"}`, http.StatusOK); !strings.Contains(body, `"api_key_set":true`) {
		t.Errorf("a trailing slash is not another address: %s", body)
	}

	// The saved key must not reach another service, in a test or after saving.
	key = ""
	c.do("POST", "/api/ai/test", `{"settings":{"base_url":"`+service.URL+`/other"},`+question+`}`, http.StatusOK)
	if key != "" {
		t.Errorf("saved key was sent to another address: %q", key)
	}
	if body := c.do("PUT", "/api/ai", `{"base_url":"`+service.URL+`/other"}`, http.StatusOK); !strings.Contains(body, `"api_key_set":false`) {
		t.Errorf("saved key survived a new address: %s", body)
	}
	if body := c.do("PUT", "/api/ai", `{"reply_delay":0}`, http.StatusOK); !strings.Contains(body, `"reply_delay":0`) {
		t.Errorf("the delay can't be turned off: %s", body)
	}
	if body := c.do("PUT", "/api/ai", `{"enabled":false}`, http.StatusOK); !strings.Contains(body, `"disabled_devices":["628"]`) {
		t.Errorf("a partial change lost something: %s", body)
	}
	if body := c.do("DELETE", "/api/ai", "", http.StatusOK); !strings.Contains(body, `"provider":""`) {
		t.Errorf("reset = %s", body)
	}
}
