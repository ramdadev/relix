package server

import (
	"encoding/json"
	"net/http"

	"github.com/matramdans/relix/internal/whatsapp"
	qrcode "github.com/skip2/go-qrcode"
)

type handler struct {
	wa     *whatsapp.Client
	apiKey string
}

func (h *handler) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.apiKey != "" && r.Header.Get("X-API-Key") != h.apiKey {
			jsonError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ok"}`))
}

func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.wa.Status())
}

func (h *handler) qr(w http.ResponseWriter, r *http.Request) {
	code := h.wa.GetQR()
	if code == "" {
		s := h.wa.Status()
		if s.LoggedIn {
			jsonError(w, "already logged in", http.StatusConflict)
		} else {
			jsonError(w, "no QR available yet, retry in a moment", http.StatusServiceUnavailable)
		}
		return
	}

	png, err := qrcode.Encode(code, qrcode.Medium, 256)
	if err != nil {
		jsonError(w, "failed to generate QR", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Write(png)
}

type sendRequest struct {
	Phone   string `json:"phone"`
	Message string `json:"message"`
}

func (h *handler) send(w http.ResponseWriter, r *http.Request) {
	var req sendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Phone == "" || req.Message == "" {
		jsonError(w, "phone and message are required", http.StatusBadRequest)
		return
	}

	if err := h.wa.SendText(r.Context(), req.Phone, req.Message); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	jsonOK(w, map[string]string{"status": "sent"})
}

func jsonOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
