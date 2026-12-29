package server

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestUIHandler(t *testing.T) {
	h := uiHandler(fstest.MapFS{
		"index.html":    {Data: []byte("<html>")},
		"assets/app.js": {Data: []byte("js")},
	})
	tests := []struct {
		path, cache string
		status      int
	}{
		{"/", "no-cache", http.StatusOK},
		{"/d/62811/inbox/123%40g.us", "no-cache", http.StatusOK},
		{"/assets/app.js", "public, max-age=31536000, immutable", http.StatusOK},
		{"/assets/old.js", "", http.StatusNotFound},
		{"/api/unknown", "", http.StatusNotFound},
		{"/mcp", "", http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if w.Code != tt.status || w.Header().Get("Cache-Control") != tt.cache {
			t.Errorf("GET %s = %d, Cache-Control %q; want %d, %q", tt.path, w.Code, w.Header().Get("Cache-Control"), tt.status, tt.cache)
		}
	}
}

func TestAuthWS(t *testing.T) {
	h := &handler{apiKey: "s3cret/+"}
	ok := h.authWS(func(w http.ResponseWriter, r *http.Request) {})
	encode := base64.RawURLEncoding.EncodeToString
	tests := []struct {
		name, header, value string
		status              int
	}{
		{"subprotocol", "Sec-WebSocket-Protocol", "relix, key." + encode([]byte("s3cret/+")), http.StatusOK},
		{"wrong subprotocol key", "Sec-WebSocket-Protocol", "relix, key." + encode([]byte("nope")), http.StatusUnauthorized},
		{"header", "X-API-Key", "s3cret/+", http.StatusOK},
		{"no key", "Sec-WebSocket-Protocol", "relix", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(http.MethodGet, "/ws", nil)
		r.Header.Set(tt.header, tt.value)
		w := httptest.NewRecorder()
		ok(w, r)
		if w.Code != tt.status {
			t.Errorf("%s: got %d, want %d", tt.name, w.Code, tt.status)
		}
	}
}
