package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/matramdans/relix/internal/whatsapp"
)

func repeatingError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	invalid := whatsapp.InvalidRepeating("")
	switch {
	case errors.As(err, &invalid):
		code = http.StatusBadRequest
	case errors.Is(err, whatsapp.ErrNoRepeating):
		code = http.StatusNotFound
	case errors.Is(err, whatsapp.ErrRepeatingState):
		code = http.StatusConflict
	}
	jsonError(w, err.Error(), code)
}

func (h *handler) listRepeating(w http.ResponseWriter, r *http.Request) {
	list, err := h.mgr.ListRepeating(r.Context(), r.PathValue("id"))
	if err != nil {
		repeatingError(w, err)
		return
	}
	jsonOK(w, map[string]any{"repeating": list})
}

func (h *handler) createRepeating(w http.ResponseWriter, r *http.Request) {
	var body whatsapp.NewRepeating
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	created, err := h.mgr.CreateRepeating(r.Context(), r.PathValue("id"), body)
	if err != nil {
		repeatingError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(created)
}

// previewRepeating tells when a rule would send, without saving it.
func (h *handler) previewRepeating(w http.ResponseWriter, r *http.Request) {
	var rule whatsapp.RepeatRule
	if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	next, err := whatsapp.PreviewRepeating(rule)
	if err != nil {
		repeatingError(w, err)
		return
	}
	jsonOK(w, map[string]any{"next": next})
}

func (h *handler) getRepeating(w http.ResponseWriter, r *http.Request) {
	found, err := h.mgr.GetRepeating(r.Context(), r.PathValue("id"), r.PathValue("repeating"))
	if err != nil {
		repeatingError(w, err)
		return
	}
	jsonOK(w, found)
}

func (h *handler) updateRepeating(w http.ResponseWriter, r *http.Request) {
	var body whatsapp.NewRepeating
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	updated, err := h.mgr.UpdateRepeating(r.Context(), r.PathValue("id"), r.PathValue("repeating"), body)
	if err != nil {
		repeatingError(w, err)
		return
	}
	jsonOK(w, updated)
}

func (h *handler) changeRepeating(w http.ResponseWriter, r *http.Request) {
	changed, err := h.mgr.ChangeRepeating(r.Context(), r.PathValue("id"), r.PathValue("repeating"), r.PathValue("action"))
	if err != nil {
		repeatingError(w, err)
		return
	}
	jsonOK(w, changed)
}

func (h *handler) deleteRepeating(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.DeleteRepeating(r.Context(), r.PathValue("id"), r.PathValue("repeating")); err != nil {
		repeatingError(w, err)
		return
	}
	jsonOK(w, map[string]any{"deleted": true})
}

func (h *handler) repeatingRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := h.mgr.RepeatingRuns(r.Context(), r.PathValue("id"), r.PathValue("repeating"))
	if err != nil {
		repeatingError(w, err)
		return
	}
	jsonOK(w, map[string]any{"runs": runs})
}
