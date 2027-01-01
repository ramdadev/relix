package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/matramdans/relix/internal/whatsapp"
)

func labelError(w http.ResponseWriter, err error) {
	var invalid whatsapp.InvalidLabel
	switch {
	case errors.As(err, &invalid):
		jsonError(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, whatsapp.ErrPinArchived), errors.Is(err, whatsapp.ErrNotPinnable):
		jsonError(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, whatsapp.ErrTooManyPinned), errors.Is(err, whatsapp.ErrOffline):
		jsonError(w, err.Error(), http.StatusConflict)
	case errors.Is(err, whatsapp.ErrLabelNotFound), errors.Is(err, whatsapp.ErrChatNotFound):
		jsonError(w, err.Error(), http.StatusNotFound)
	default:
		jsonError(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *handler) listLabels(w http.ResponseWriter, r *http.Request) {
	labels, err := h.mgr.Labels(r.Context())
	if err != nil {
		labelError(w, err)
		return
	}
	jsonOK(w, map[string]any{"labels": labels})
}

func (h *handler) saveLabel(w http.ResponseWriter, r *http.Request) {
	var label whatsapp.Label
	if err := json.NewDecoder(r.Body).Decode(&label); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	label.ID = r.PathValue("label") // empty for a new one
	label, err := h.mgr.SaveLabel(r.Context(), label)
	if err != nil {
		labelError(w, err)
		return
	}
	jsonOK(w, label)
}

func (h *handler) deleteLabel(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.DeleteLabel(r.Context(), r.PathValue("label")); err != nil {
		labelError(w, err)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

func (h *handler) updateChat(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	var change struct {
		Name     *string  `json:"name"`
		Labels   []string `json:"labels"`
		Pinned   *bool    `json:"pinned"`
		Archived *bool    `json:"archived"`
	}
	if err := json.NewDecoder(r.Body).Decode(&change); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	place, err := h.mgr.PlaceChat(r.Context(), r.PathValue("id"), r.PathValue("jid"), change.Pinned, change.Archived)
	if err != nil {
		labelError(w, err)
		return
	}
	info, err := h.mgr.UpdateChat(r.Context(), r.PathValue("id"), r.PathValue("jid"), change.Name, change.Labels)
	if err != nil {
		labelError(w, err)
		return
	}
	jsonOK(w, struct {
		whatsapp.ChatInfo
		whatsapp.ChatPlace
	}{info, place})
}

func (h *handler) deleteChat(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	if err := h.mgr.DeleteChat(r.Context(), r.PathValue("id"), r.PathValue("jid")); err != nil {
		labelError(w, err)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}
