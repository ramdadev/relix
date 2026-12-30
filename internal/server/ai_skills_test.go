package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/matramdans/relix/internal/whatsapp"
)

func TestAISkills(t *testing.T) {
	c, _ := newClient(t, "global")
	c.do("GET", "/api/ai/skills", "", http.StatusUnauthorized)
	c.do("PUT", "/api/devices/628/chats/629/ai", `{}`, http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")
	var skill whatsapp.AISkill
	body := c.do("POST", "/api/ai/skills", `{"name":" Prices ","instructions":"Shoes cost 100","all_chats":true}`, http.StatusOK)
	if err := json.Unmarshal([]byte(body), &skill); err != nil || skill.Name != "Prices" || skill.ID == "" || !skill.AllChats {
		t.Fatalf("skill = %+v, %v", skill, err)
	}
	c.do("POST", "/api/ai/skills", `{"name":"prices","instructions":"x"}`, http.StatusBadRequest) // taken
	c.do("PUT", "/api/ai/skills/"+skill.ID, `{"name":"Prices","instructions":"Shoes cost 90"}`, http.StatusOK)
	c.do("PUT", "/api/ai/skills/unknown", `{"name":"New","instructions":"x"}`, http.StatusNotFound)
	c.do("GET", "/api/devices/628/chats/629/ai", "", http.StatusNotFound)
	c.do("DELETE", "/api/ai/skills/"+skill.ID, "", http.StatusOK)
	c.do("DELETE", "/api/ai/skills/"+skill.ID, "", http.StatusNotFound)
}
