package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestUpdateSettings(t *testing.T) {
	c, _ := newClient(t, "global")
	c.do("GET", "/api/updates", "", http.StatusUnauthorized)
	c.do("PUT", "/api/updates", `{"enabled":false}`, http.StatusUnauthorized)
	c.do("POST", "/api/updates/check", "", http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")
	c.do("POST", "/api/updates/check", "", http.StatusConflict) // not a release
	if body := c.do("GET", "/api/updates", "", http.StatusOK); strings.TrimSpace(body) != `{"current":"dev","supported":false,"enabled":true,"available":false}` {
		t.Errorf("default = %s", body)
	}
	c.do("PUT", "/api/updates", `{}`, http.StatusBadRequest)
	if body := c.do("PUT", "/api/updates", `{"enabled":false}`, http.StatusOK); !strings.Contains(body, `"enabled":false`) {
		t.Errorf("turned off = %s", body)
	}
	c.do("POST", "/api/updates/install", `{}`, http.StatusBadRequest)
	c.do("POST", "/api/updates/install", `{"version":"9.9.9"}`, http.StatusConflict)
	key, err := c.server.mgr.CreateDeviceKey(t.Context(), "628111", "app")
	if err != nil {
		t.Fatal(err)
	}
	c.header.Set("X-API-Key", key)
	c.do("POST", "/api/updates/install", `{"version":"9.9.9"}`, http.StatusUnauthorized)
}
