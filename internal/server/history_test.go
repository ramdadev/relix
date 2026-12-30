package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestHistorySettings(t *testing.T) {
	c, _ := newClient(t, "global")
	c.do("GET", "/api/history", "", http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")
	if body := c.do("GET", "/api/history", "", http.StatusOK); strings.TrimSpace(body) != `{"save":true,"days":30}` {
		t.Errorf("default = %s", body)
	}
	c.do("PUT", "/api/history", `{"days":-1}`, http.StatusBadRequest)
	if body := c.do("PUT", "/api/history", `{"save":false}`, http.StatusOK); strings.TrimSpace(body) != `{"save":false,"days":30}` {
		t.Errorf("a partial change = %s", body)
	}
	c.do("GET", "/api/devices/628/chats", "", http.StatusNotFound)
	c.do("GET", "/api/devices/628/chats/629/messages", "", http.StatusNotFound)
	c.do("POST", "/api/devices/628/chats/629/history", "", http.StatusNotFound)
}
