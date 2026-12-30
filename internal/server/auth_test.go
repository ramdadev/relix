package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/whatsapp"
	"golang.org/x/crypto/bcrypt"
)

func init() { passwordCost = bcrypt.MinCost }

type client struct {
	t      *testing.T
	server *Server
	header http.Header
	cookie *http.Cookie
}

func newClient(t *testing.T, apiKey string) (*client, config.DatabaseConfig) {
	t.Helper()
	db := config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}
	mgr, err := whatsapp.NewManager(t.Context(), config.Config{Database: db})
	if err != nil {
		t.Fatal(err)
	}
	return &client{t: t, server: New(&config.Config{APIKey: apiKey}, mgr, func() {}), header: http.Header{}}, db
}

// do sends a request, keeps any session cookie, and checks the status.
func (c *client) do(method, path, body string, want int) string {
	c.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for name, values := range c.header {
		r.Header[name] = values
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.server.mux.ServeHTTP(w, r)
	if w.Code != want {
		c.t.Errorf("%s %s %s = %d %s, want %d", method, path, body, w.Code, w.Body, want)
	}
	for _, cookie := range w.Result().Cookies() {
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
			c.t.Errorf("session cookie is not protected: %v", cookie)
		}
		c.cookie = cookie
	}
	return w.Body.String()
}

func TestDashboardPassword(t *testing.T) {
	c, db := newClient(t, "server-key")

	// Nothing is open before a password is set.
	closed := []string{"/api/devices", "/api/devices/1/status", "/ws", "/docs", "/openapi.json", "/metrics"}
	for _, path := range closed {
		c.do("GET", path, "", http.StatusUnauthorized)
	}
	c.do("GET", "/health", "", http.StatusOK)
	c.do("GET", "/api/health", "", http.StatusUnauthorized)
	if got := c.do("GET", "/api/auth", "", http.StatusOK); !strings.Contains(got, `"setup_required":true`) {
		t.Errorf("fresh server state = %s", got)
	}
	c.do("POST", "/api/auth/login", `{"password":""}`, http.StatusConflict)
	c.do("POST", "/api/auth/setup", `{"password":"short","api_key":"server-key"}`, http.StatusBadRequest)
	c.do("POST", "/api/auth/setup", `{"password":"`+strings.Repeat("x", 73)+`","api_key":"server-key"}`, http.StatusBadRequest)
	c.do("POST", "/api/auth/setup", `{"password":"first password","api_key":"server-key"}`, http.StatusOK)
	first := c.cookie
	c.do("GET", "/api/devices", "", http.StatusOK)
	c.do("POST", "/api/auth/setup", `{"password":"taken over","api_key":"server-key"}`, http.StatusConflict)

	// It only opens the API for its own session.
	c.cookie = nil
	for _, path := range closed {
		c.do("GET", path, "", http.StatusUnauthorized)
	}
	c.do("POST", "/mcp", `{}`, http.StatusUnauthorized)
	c.do("PUT", "/api/auth/password", `{}`, http.StatusUnauthorized)

	// A second browser signs in, then changes the password.
	c.do("POST", "/api/auth/login", `{"password":"nope"}`, http.StatusUnauthorized)
	c.do("POST", "/api/auth/login", `{"password":"first password"}`, http.StatusOK)
	c.do("PUT", "/api/auth/password", `{"current_password":"nope","new_password":"second password"}`, http.StatusForbidden)
	c.do("PUT", "/api/auth/password", `{"current_password":"first password","new_password":"second password"}`, http.StatusOK)
	c.do("GET", "/api/devices", "", http.StatusOK)
	second := c.cookie
	c.cookie = first
	c.do("GET", "/api/devices", "", http.StatusUnauthorized)

	// Other sites can't use the session.
	c.cookie = second
	c.header.Set("Sec-Fetch-Site", "cross-site")
	c.do("GET", "/api/devices", "", http.StatusUnauthorized)
	c.do("POST", "/api/auth/logout", "", http.StatusForbidden)
	c.header = http.Header{"Origin": {"http://evil.example"}}
	c.do("GET", "/ws", "", http.StatusUnauthorized)
	c.header = http.Header{"Origin": {"http://example.com"}} // httptest's default host
	c.do("GET", "/api/devices", "", http.StatusOK)

	c.do("POST", "/api/auth/logout", "", http.StatusNoContent)
	c.cookie = second
	c.do("GET", "/api/devices", "", http.StatusUnauthorized)

	// The reset command works next to a running server and ends its sessions.
	c.do("POST", "/api/auth/login", `{"password":"second password"}`, http.StatusOK)
	for _, want := range []bool{true, false} {
		if removed, err := whatsapp.ClearDashboardPassword(t.Context(), db); err != nil || removed != want {
			t.Errorf("ClearDashboardPassword = %v, %v; want %v", removed, err, want)
		}
	}
	if got := c.do("GET", "/api/auth", "", http.StatusOK); !strings.Contains(got, `"setup_required":true`) || !strings.Contains(got, `"signed_in":false`) {
		t.Errorf("state after reset = %s", got)
	}
}

func TestDashboardPasswordWithAPIKey(t *testing.T) {
	c, _ := newClient(t, "server-key")
	c.do("POST", "/api/auth/setup", `{"password":"long enough","api_key":""}`, http.StatusUnauthorized)
	c.do("POST", "/api/auth/setup", `{"password":"long enough"}`, http.StatusUnauthorized)
	c.do("POST", "/api/auth/setup", `{"password":"long enough","api_key":"server-key"}`, http.StatusOK)
	c.do("GET", "/api/devices", "", http.StatusOK)

	c.cookie = nil
	c.do("GET", "/api/devices", "", http.StatusUnauthorized)
	c.header.Set("X-API-Key", "server-key")
	c.do("GET", "/api/devices", "", http.StatusOK)
	c.header = http.Header{"Authorization": {"Bearer server-key"}}
	c.do("GET", "/metrics", "", http.StatusOK)
}

// A server that somehow has no key lets nobody in, rather than everybody.
func TestNoAPIKeyIsClosed(t *testing.T) {
	c, _ := newClient(t, "")
	c.do("GET", "/api/devices", "", http.StatusUnauthorized)
	c.do("POST", "/api/auth/setup", `{"password":"long enough","api_key":""}`, http.StatusUnauthorized)
}

func TestDeviceKey(t *testing.T) {
	c, _ := newClient(t, "server-key")
	c.do("POST", "/api/auth/setup", `{"password":"long enough","api_key":"server-key"}`, http.StatusOK)
	key, err := c.server.mgr.CreateDeviceKey(t.Context(), "628111", "test")
	if err != nil {
		t.Fatal(err)
	}
	c.cookie = nil
	c.header.Set("X-API-Key", key)
	c.do("GET", "/api/devices/628111/scheduled", "", http.StatusOK)
	c.do("GET", "/api/devices/628222/scheduled", "", http.StatusForbidden)
	c.do("GET", "/api/devices", "", http.StatusUnauthorized)
}

func TestLoginAttemptsAreLimited(t *testing.T) {
	c, _ := newClient(t, "server-key")
	c.do("POST", "/api/auth/setup", `{"password":"long enough","api_key":"server-key"}`, http.StatusOK)
	for i := range loginBurst {
		c.header.Set("X-Forwarded-For", "10.0.0."+string(rune('1'+i)))
		c.do("POST", "/api/auth/login", `{"password":"guess"}`, http.StatusUnauthorized)
	}
	c.do("POST", "/api/auth/login", `{"password":"long enough"}`, http.StatusTooManyRequests)
}
