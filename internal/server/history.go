package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/matramdans/relix/internal/whatsapp"
)

const defaultHistoryPage = 50

func (h *handler) getHistory(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.mgr.HistorySettings())
}

func (h *handler) setHistory(w http.ResponseWriter, r *http.Request) {
	var change struct {
		Save *bool `json:"save"`
		Days *int  `json:"days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&change); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	settings, err := h.mgr.UpdateHistorySettings(r.Context(), func(s *whatsapp.HistorySettings) {
		set(&s.Save, change.Save)
		set(&s.Days, change.Days)
	})
	if errors.Is(err, whatsapp.ErrInvalidHistorySettings) {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, settings)
}

func (h *handler) getLinkPreviews(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]bool{"enabled": h.mgr.LinkPreviews()})
}

func (h *handler) setLinkPreviews(w http.ResponseWriter, r *http.Request) {
	var change struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&change); err != nil || change.Enabled == nil {
		jsonError(w, "enabled must be true or false", http.StatusBadRequest)
		return
	}
	if err := h.mgr.SetLinkPreviews(r.Context(), *change.Enabled); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.getLinkPreviews(w, r)
}

// messageStats counts messages since a moment, or since midnight on the server.
func (h *handler) messageStats(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	since := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if value := r.URL.Query().Get("since"); value != "" {
		var err error
		if since, err = time.Parse(time.RFC3339, value); err != nil {
			jsonError(w, "since must be a time such as 2026-01-15T00:00:00Z", http.StatusBadRequest)
			return
		}
	}
	count, err := h.mgr.CountMessages(r.Context(), since)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, count)
}

// knownDevice answers 404 and returns false when the device in the path doesn't exist.
func (h *handler) knownDevice(w http.ResponseWriter, r *http.Request) bool {
	_, ok := h.mgr.DeviceStatus(r.PathValue("id"))
	if !ok {
		jsonError(w, "device not found", http.StatusNotFound)
	}
	return ok
}

// linkImage serves a picture that came from someone else, so only as the picture it was checked to be.
func (h *handler) linkImage(w http.ResponseWriter, r *http.Request) {
	data, kind, err := h.mgr.LinkImage(r.PathValue("id"), r.PathValue("msg_id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(data)
}

func (h *handler) listChats(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	chats, err := h.mgr.Chats(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"chats": chats})
}

func (h *handler) listContacts(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	contacts, err := h.mgr.Contacts(r.Context(), r.PathValue("id"), r.URL.Query().Get("all") == "true")
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"contacts": contacts})
}

func (h *handler) listMessages(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	limit := defaultHistoryPage
	if value := r.URL.Query().Get("limit"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > whatsapp.MaxHistoryPage {
			jsonError(w, "limit must be between 1 and "+strconv.Itoa(whatsapp.MaxHistoryPage), http.StatusBadRequest)
			return
		}
		limit = n
	}
	messages, more, err := h.mgr.ChatMessages(r.Context(), r.PathValue("id"), r.PathValue("jid"), r.URL.Query().Get("before"), limit)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"messages": messages, "has_more": more})
}

func (h *handler) markChatRead(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	if err := h.mgr.MarkChatRead(r.Context(), r.PathValue("id"), r.PathValue("jid")); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

func (h *handler) requestHistory(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	err := h.mgr.RequestHistory(r.Context(), r.PathValue("id"), r.PathValue("jid"))
	if errors.Is(err, whatsapp.ErrNoOldestMessage) {
		jsonError(w, err.Error(), http.StatusConflict)
		return
	}
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{"status": "requested"})
}
