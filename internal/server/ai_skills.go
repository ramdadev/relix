package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/matramdans/relix/internal/whatsapp"
)

func skillError(w http.ResponseWriter, err error) {
	if errors.Is(err, whatsapp.ErrSkillNotFound) {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	aiFailed(w, err, http.StatusInternalServerError)
}

func (h *handler) listSkills(w http.ResponseWriter, r *http.Request) {
	skills, err := h.mgr.AISkills(r.Context())
	if err != nil {
		skillError(w, err)
		return
	}
	jsonOK(w, map[string]any{"skills": skills})
}

func (h *handler) saveSkill(w http.ResponseWriter, r *http.Request) {
	var skill whatsapp.AISkill
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&skill); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	skill.ID = r.PathValue("skill") // empty for a new one
	skill, err := h.mgr.SaveAISkill(r.Context(), skill)
	if err != nil {
		skillError(w, err)
		return
	}
	jsonOK(w, skill)
}

func (h *handler) deleteSkill(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.DeleteAISkill(r.Context(), r.PathValue("skill")); err != nil {
		skillError(w, err)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

func (h *handler) getChatAI(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	chat, err := h.mgr.ChatAI(r.Context(), r.PathValue("id"), r.PathValue("jid"))
	if err != nil {
		skillError(w, err)
		return
	}
	jsonOK(w, chat)
}

func (h *handler) setChatAI(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	var change struct {
		Reply        *string  `json:"reply"`
		Instructions *string  `json:"instructions"`
		Skills       []string `json:"skills"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&change); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	chat, err := h.mgr.UpdateChatAI(r.Context(), r.PathValue("id"), r.PathValue("jid"), func(c *whatsapp.ChatAI) {
		set(&c.Reply, change.Reply)
		set(&c.Instructions, change.Instructions)
		if change.Skills != nil {
			c.Skills = change.Skills
		}
	})
	if err != nil {
		skillError(w, err)
		return
	}
	jsonOK(w, chat)
}
