package server

import (
	"net/http"
	"testing"
)

func TestSetDeviceWebhook(t *testing.T) {
	c, _ := newClient(t, "global")
	const path = "/api/devices/628/webhook"
	c.do("PUT", path, `{"webhook_url":""}`, http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")
	for _, body := range []string{`{}`, `{"webhook_url":"example.com/hook"}`, `{"webhook_url":"ftp://example.com"}`, `{"webhook_url":"https://"}`} {
		c.do("PUT", path, body, http.StatusBadRequest)
	}
	c.do("PUT", path, `{"webhook_url":" https://example.com/hook "}`, http.StatusNotFound)
	c.do("POST", "/api/devices", `{"webhook_url":"example.com"}`, http.StatusBadRequest)
	c.do("POST", "/api/devices/pair", `{"phone":"628","webhook_url":"example.com"}`, http.StatusBadRequest)
}
