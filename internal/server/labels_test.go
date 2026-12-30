package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/matramdans/relix/internal/whatsapp"
)

func TestLabels(t *testing.T) {
	c, _ := newClient(t, "global")
	c.do("GET", "/api/labels", "", http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")
	var label whatsapp.Label
	if err := json.Unmarshal([]byte(c.do("POST", "/api/labels", `{"name":" Paid ","color":"green"}`, http.StatusOK)), &label); err != nil || label.Name != "Paid" || label.ID == "" {
		t.Fatalf("label = %+v, %v", label, err)
	}
	c.do("POST", "/api/labels", `{"name":"paid","color":"blue"}`, http.StatusBadRequest) // taken
	c.do("POST", "/api/labels", `{"name":"","color":"blue"}`, http.StatusBadRequest)
	c.do("POST", "/api/labels", `{"name":"New","color":"#fff"}`, http.StatusBadRequest)
	c.do("PUT", "/api/labels/"+label.ID, `{"name":"PAID","color":"blue"}`, http.StatusOK)
	c.do("PUT", "/api/labels/unknown", `{"name":"New","color":"blue"}`, http.StatusNotFound)
	if body := c.do("GET", "/api/labels", "", http.StatusOK); !strings.Contains(body, `"name":"PAID","color":"blue"`) {
		t.Errorf("labels = %s", body)
	}
	c.do("PUT", "/api/devices/628/chats/629", `{"name":"x"}`, http.StatusNotFound)
	c.do("GET", "/api/devices/628/contacts", "", http.StatusNotFound)
	c.do("DELETE", "/api/labels/"+label.ID, "", http.StatusOK)
	c.do("DELETE", "/api/labels/"+label.ID, "", http.StatusNotFound)
}
