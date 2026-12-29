package ai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func TestReply(t *testing.T) {
	tests := []struct {
		name, provider string
		status         int
		body           string
		want, wantErr  string
	}{
		{"claude skips thinking", "anthropic", 200, `{"content":[{"type":"thinking","thinking":""},{"type":"text","text":"Hi "},{"type":"text","text":"there"}],"stop_reason":"end_turn"}`, "Hi there", ""},
		{"claude refuses", "anthropic", 200, `{"content":[],"stop_reason":"refusal"}`, "", "declined"},
		{"claude runs out while thinking", "anthropic", 200, `{"content":[{"type":"thinking","thinking":""}],"stop_reason":"max_tokens"}`, "", "max_tokens"},
		{"claude error", "anthropic", 401, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, "", "401: invalid x-api-key"},
		{"openai", "openai", 200, `{"choices":[{"message":{"content":"Hello"},"finish_reason":"stop"}]}`, "Hello", ""},
		{"openai without choices", "openai", 200, `{}`, "", "no reply"},
		{"plain error field", "openai", 404, `{"error":"model not found"}`, "", "404: model not found"},
		{"proxy error page", "openai", 502, `<h1>Bad gateway</h1>`, "", "502: <h1>Bad gateway"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := New(tt.provider, "key", "model", "", "", nil, 0)
			r.client.Transport = transport(func(*http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
				return w.Result(), nil
			})
			got, err := r.Reply(t.Context(), []Turn{{Role: "user", Content: "Hi"}})
			if got != tt.want || (err == nil) != (tt.wantErr == "") || (err != nil && !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("Reply() = %q, %v; want %q, %q", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
