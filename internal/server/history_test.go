package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestHistorySettings(t *testing.T) {
	c, _ := newClient(t, "global")
	c.do("GET", "/api/history", "", http.StatusUnauthorized)
	c.do("GET", "/api/stats", "", http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")
	if body := c.do("GET", "/api/history", "", http.StatusOK); strings.TrimSpace(body) != `{"save":true,"days":30}` {
		t.Errorf("default = %s", body)
	}
	c.do("GET", "/api/stats?since=today", "", http.StatusBadRequest)
	if body := c.do("GET", "/api/stats?since=2026-01-15T00:00:00%2B07:00", "", http.StatusOK); strings.TrimSpace(body) != `{"since":"2026-01-15T00:00:00+07:00","sent":0,"received":0,"saved":true}` {
		t.Errorf("counts = %s", body)
	}
	c.do("PUT", "/api/history", `{"days":-1}`, http.StatusBadRequest)
	if body := c.do("PUT", "/api/history", `{"save":false}`, http.StatusOK); strings.TrimSpace(body) != `{"save":false,"days":30}` {
		t.Errorf("a partial change = %s", body)
	}
	if body := c.do("GET", "/api/stats", "", http.StatusOK); !strings.Contains(body, `"saved":false`) {
		t.Errorf("counts without saving = %s", body)
	}
	c.do("GET", "/api/devices/628/chats", "", http.StatusNotFound)
	c.do("GET", "/api/devices/628/chats/629/messages", "", http.StatusNotFound)
	c.do("POST", "/api/devices/628/chats/629/history", "", http.StatusNotFound)
}

func TestLinkPreviewSetting(t *testing.T) {
	c, _ := newClient(t, "global")
	const path = "/api/link-previews"
	c.do("PUT", path, `{"enabled":false}`, http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")
	for _, step := range []struct{ body, want string }{{"", "true"}, {`{"enabled":false}`, "false"}, {"", "false"}} {
		method := "PUT"
		if step.body == "" {
			method = "GET"
		}
		if body := c.do(method, path, step.body, http.StatusOK); strings.TrimSpace(body) != `{"enabled":`+step.want+`}` {
			t.Errorf("%s %s = %s", method, step.body, body)
		}
	}
	c.do("PUT", path, `{}`, http.StatusBadRequest)
}
