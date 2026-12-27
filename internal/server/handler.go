package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
	"github.com/matramdans/relix/internal/whatsapp"
	qrcode "github.com/skip2/go-qrcode"
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func (h *handler) wsEvents(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("ws upgrade failed", "err", err)
		return
	}
	h.mgr.Hub.Register(conn)
	defer func() {
		h.mgr.Hub.Unregister(conn)
		conn.Close()
	}()
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
}

type handler struct {
	mgr    *whatsapp.Manager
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

func (h *handler) listDevices(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.mgr.Devices())
}

type addDeviceReq struct {
	WebhookURL string `json:"webhook_url"`
}

func (h *handler) addDevice(w http.ResponseWriter, r *http.Request) {
	var req addDeviceReq
	json.NewDecoder(r.Body).Decode(&req) // body is optional

	id, err := h.mgr.AddDevice(r.Context(), req.WebhookURL)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, map[string]string{"device_id": id})
}

func (h *handler) removeDevice(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.RemoveDevice(r.Context(), r.PathValue("id")); err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) deviceQR(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	code := h.mgr.GetQR(id)
	if code == "" {
		info, ok := h.mgr.DeviceStatus(id)
		if !ok {
			jsonError(w, "device not found", http.StatusNotFound)
		} else if info.LoggedIn {
			jsonError(w, "already logged in", http.StatusConflict)
		} else {
			jsonError(w, "no QR yet, retry in a moment", http.StatusServiceUnavailable)
		}
		return
	}
	png, err := qrcode.Encode(code, qrcode.Medium, 256)
	if err != nil {
		jsonError(w, "qr encode failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(png)
}

func (h *handler) deviceStatus(w http.ResponseWriter, r *http.Request) {
	info, ok := h.mgr.DeviceStatus(r.PathValue("id"))
	if !ok {
		jsonError(w, "device not found", http.StatusNotFound)
		return
	}
	jsonOK(w, info)
}

type sendTextReq struct {
	Phone         string `json:"phone"`
	Message       string `json:"message"`
	QuotedID      string `json:"quoted_id"`     // message ID to reply to
	QuotedSender  string `json:"quoted_sender"` // phone of original sender
}

func (h *handler) sendText(w http.ResponseWriter, r *http.Request) {
	var req sendTextReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.Message == "" {
		jsonError(w, "phone and message required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.SendText(r.Context(), r.PathValue("id"), req.Phone, req.Message, req.QuotedID, req.QuotedSender); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent"})
}

type markReadReq struct {
	Phone     string `json:"phone"`      // chat phone (or group JID)
	MessageID string `json:"message_id"`
	Sender    string `json:"sender"`     // who sent the message; same as phone for private chats
}

func (h *handler) markRead(w http.ResponseWriter, r *http.Request) {
	var req markReadReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.MessageID == "" {
		jsonError(w, "phone and message_id required", http.StatusBadRequest)
		return
	}
	if req.Sender == "" {
		req.Sender = req.Phone
	}
	if err := h.mgr.MarkRead(r.Context(), r.PathValue("id"), req.Phone, req.MessageID, req.Sender); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

type checkPhonesReq struct {
	Phones []string `json:"phones"`
}

func (h *handler) checkPhones(w http.ResponseWriter, r *http.Request) {
	var req checkPhonesReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Phones) == 0 {
		jsonError(w, "phones array required", http.StatusBadRequest)
		return
	}
	result, err := h.mgr.CheckPhones(r.Context(), r.PathValue("id"), req.Phones)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, result)
}

// sendMedia handles both JSON (URL-based) and multipart (file upload).
func (h *handler) sendMedia(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		h.sendMediaUpload(w, r)
		return
	}
	h.sendMediaURL(w, r)
}

type sendMediaReq struct {
	Phone   string `json:"phone"`
	URL     string `json:"url"`
	Caption string `json:"caption"`
}

func (h *handler) sendMediaURL(w http.ResponseWriter, r *http.Request) {
	var req sendMediaReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.URL == "" {
		jsonError(w, "phone and url required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.SendMedia(r.Context(), r.PathValue("id"), req.Phone, req.URL, req.Caption); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent"})
}

func (h *handler) sendMediaUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		jsonError(w, "failed to parse form", http.StatusBadRequest)
		return
	}

	phone := r.FormValue("phone")
	caption := r.FormValue("caption")
	if phone == "" {
		jsonError(w, "phone required", http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		jsonError(w, "file required", http.StatusBadRequest)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		jsonError(w, "failed to read file", http.StatusInternalServerError)
		return
	}

	mimeType := header.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}

	if err := h.mgr.SendMediaData(r.Context(), r.PathValue("id"), phone, data, mimeType, header.Filename, caption); err != nil {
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
