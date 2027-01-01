package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"github.com/matramdans/relix/internal/whatsapp"
	qrcode "github.com/skip2/go-qrcode"
	watypes "go.mau.fi/whatsmeow/types"
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin:  func(r *http.Request) bool { return true },
	Subprotocols: []string{wsProtocol},
}

// Browsers cannot set headers on a WebSocket handshake, so the dashboard offers
// "relix" plus "key.<base64url API key>" as subprotocols instead.
const (
	wsProtocol  = "relix"
	wsKeyPrefix = "key."
)

func (h *handler) authWS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") == "" {
			for _, p := range websocket.Subprotocols(r) {
				if enc, ok := strings.CutPrefix(p, wsKeyPrefix); ok {
					if key, err := base64.RawURLEncoding.DecodeString(enc); err == nil {
						r.Header.Set("X-API-Key", string(key))
					}
				}
			}
		}
		h.auth(next)(w, r)
	}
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
	mgr       *whatsapp.Manager
	apiKey    string
	allowlist []string
	sessions  sessions
	restart   func()
}

// ipAllowlist middleware restricts access to whitelisted IPs/CIDRs.
// If allowlist is empty, all IPs are permitted.
func (h *handler) ipAllowlist(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(h.allowlist) == 0 {
			next(w, r)
			return
		}
		ip := realIP(r)
		for _, allowed := range h.allowlist {
			if ip == allowed || matchCIDR(allowed, ip) {
				next(w, r)
				return
			}
		}
		jsonError(w, "forbidden", http.StatusForbidden)
	}
}

// realIP extracts the client IP from X-Forwarded-For or RemoteAddr.
func realIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		return strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}

// matchCIDR reports whether ip falls within the given CIDR range.
// If cidr is not a valid CIDR notation, it is compared as a plain IP.
func matchCIDR(cidr, ip string) bool {
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		return cidr == ip
	}
	return network.Contains(net.ParseIP(ip))
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	w.Header().Set("Content-Type", "application/json")
	if err := h.mgr.Ping(ctx); err != nil {
		slog.Warn("the database doesn't answer", "err", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"status":"error"}`))
		return
	}
	w.Write([]byte(`{"status":"ok"}`))
}

func (h *handler) serverHealth(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.mgr.Health(r.Context()))
}

func (h *handler) getUpdates(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.mgr.Updates())
}

func (h *handler) setUpdates(w http.ResponseWriter, r *http.Request) {
	var change struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&change); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if change.Enabled == nil {
		jsonError(w, "enabled must be true or false", http.StatusBadRequest)
		return
	}
	updates, err := h.mgr.SetUpdates(r.Context(), *change.Enabled)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, updates)
}

func (h *handler) checkUpdates(w http.ResponseWriter, r *http.Request) {
	updates, err := h.mgr.CheckUpdates(r.Context())
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, whatsapp.ErrOwnBuild) {
			code = http.StatusConflict
		}
		jsonError(w, err.Error(), code)
		return
	}
	jsonOK(w, updates)
}

// installUpdate answers before Relix restarts with the new version.
func (h *handler) installUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Version == "" {
		jsonError(w, "version required", http.StatusBadRequest)
		return
	}
	// Closing the page doesn't stop it halfway.
	if err := h.mgr.InstallUpdate(context.WithoutCancel(r.Context()), body.Version); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, whatsapp.ErrNoUpdate) {
			code = http.StatusConflict
		}
		jsonError(w, err.Error(), code)
		return
	}
	jsonOK(w, map[string]any{"installed": body.Version, "restarting": true})
	time.AfterFunc(500*time.Millisecond, h.restart) // the answer has to arrive first
}

func (h *handler) listDevices(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.mgr.Devices())
}

// cleanLabel trims a device label and reports whether it is short enough.
func cleanLabel(label string) (string, bool) {
	label = strings.TrimSpace(label)
	return label, utf8.RuneCountInString(label) <= maxLabelLength
}

const (
	maxLabelLength = 50
	labelTooLong   = "label must be 50 characters or fewer"
)

func (h *handler) setDeviceLabel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Label *string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Label == nil {
		jsonError(w, "label required (empty string to clear)", http.StatusBadRequest)
		return
	}
	label, ok := cleanLabel(*req.Label)
	if !ok {
		jsonError(w, labelTooLong, http.StatusBadRequest)
		return
	}
	id := r.PathValue("id")
	if _, ok := h.mgr.DeviceStatus(id); !ok {
		jsonError(w, "device not found", http.StatusNotFound)
		return
	}
	if err := h.mgr.SetDeviceLabel(r.Context(), id, label); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"device_id": id, "label": label})
}

const badWebhookURL = "webhook_url must be a full URL that starts with http:// or https://"

// cleanWebhookURL trims a webhook URL and reports whether it is usable. Empty is fine.
func cleanWebhookURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	return raw, raw == "" || whatsapp.IsWebURL(raw)
}

func (h *handler) setDeviceWebhook(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WebhookURL *string `json:"webhook_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.WebhookURL == nil {
		jsonError(w, "webhook_url required (empty string for the one in Integrations)", http.StatusBadRequest)
		return
	}
	webhook, ok := cleanWebhookURL(*req.WebhookURL)
	if !ok {
		jsonError(w, badWebhookURL, http.StatusBadRequest)
		return
	}
	id := r.PathValue("id")
	if _, ok := h.mgr.DeviceStatus(id); !ok {
		jsonError(w, "device not found", http.StatusNotFound)
		return
	}
	info, err := h.mgr.SetDeviceWebhook(r.Context(), id, webhook)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"device_id": id, "webhook_url": info.WebhookURL, "webhook_default": info.WebhookDefault})
}

type addDeviceReq struct {
	WebhookURL string `json:"webhook_url"`
	Label      string `json:"label"`
}

func (h *handler) addDevice(w http.ResponseWriter, r *http.Request) {
	var req addDeviceReq
	json.NewDecoder(r.Body).Decode(&req) // body is optional

	label, ok := cleanLabel(req.Label)
	if !ok {
		jsonError(w, labelTooLong, http.StatusBadRequest)
		return
	}
	webhook, ok := cleanWebhookURL(req.WebhookURL)
	if !ok {
		jsonError(w, badWebhookURL, http.StatusBadRequest)
		return
	}
	id, err := h.mgr.AddDevice(r.Context(), webhook, label)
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
	Phone        string `json:"phone"`
	Message      string `json:"message"`
	QuotedID     string `json:"quoted_id"`     // message ID to reply to
	QuotedSender string `json:"quoted_sender"` // phone of original sender
	Queued       bool   `json:"queued"`        // if true, enqueue instead of sending immediately
}

func (h *handler) sendText(w http.ResponseWriter, r *http.Request) {
	var req sendTextReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.Message == "" {
		jsonError(w, "phone and message required", http.StatusBadRequest)
		return
	}
	if req.Queued {
		msg, err := h.mgr.EnqueueMessage(r.Context(), r.PathValue("id"), req.Phone, req.Message)
		if err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
		jsonOK(w, msg)
		return
	}
	msgID, err := h.mgr.SendText(r.Context(), r.PathValue("id"), req.Phone, req.Message, req.QuotedID, req.QuotedSender)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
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

// quoteReq names the message that a new one replies to.
type quoteReq struct {
	QuotedID     string `json:"quoted_id"`
	QuotedSender string `json:"quoted_sender"`
}

func (q quoteReq) quote(r *http.Request) context.Context {
	return whatsapp.WithQuote(r.Context(), q.QuotedID, q.QuotedSender)
}

func formQuote(r *http.Request) context.Context {
	return quoteReq{r.FormValue("quoted_id"), r.FormValue("quoted_sender")}.quote(r)
}

type sendMediaReq struct {
	quoteReq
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
	msgID, err := h.mgr.SendMedia(req.quote(r), r.PathValue("id"), req.Phone, req.URL, req.Caption)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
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

	msgID, err := h.mgr.SendMediaData(formQuote(r), r.PathValue("id"), phone, data, mimeType, header.Filename, caption)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
}

// --- device enhancements ---

func (h *handler) reconnectDevice(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.ReconnectDevice(r.Context(), r.PathValue("id")); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

type addDeviceWithPairingReq struct {
	Phone      string `json:"phone"`
	WebhookURL string `json:"webhook_url"`
	Label      string `json:"label"`
}

func (h *handler) addDeviceWithPairing(w http.ResponseWriter, r *http.Request) {
	var req addDeviceWithPairingReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" {
		jsonError(w, "phone required", http.StatusBadRequest)
		return
	}
	label, ok := cleanLabel(req.Label)
	if !ok {
		jsonError(w, labelTooLong, http.StatusBadRequest)
		return
	}
	webhook, ok := cleanWebhookURL(req.WebhookURL)
	if !ok {
		jsonError(w, badWebhookURL, http.StatusBadRequest)
		return
	}
	deviceID, code, err := h.mgr.AddDeviceWithPairing(r.Context(), req.Phone, webhook, label)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, map[string]string{"device_id": deviceID, "code": code})
}

// --- send types ---

func (h *handler) sendSticker(w http.ResponseWriter, r *http.Request) {
	var data []byte
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			jsonError(w, "failed to parse form", http.StatusBadRequest)
			return
		}
		phone := r.FormValue("phone")
		if phone == "" {
			jsonError(w, "phone required", http.StatusBadRequest)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			jsonError(w, "file required", http.StatusBadRequest)
			return
		}
		defer file.Close()
		b, err := io.ReadAll(file)
		if err != nil {
			jsonError(w, "failed to read file", http.StatusInternalServerError)
			return
		}
		msgID, err := h.mgr.SendSticker(formQuote(r), r.PathValue("id"), phone, b)
		if err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
		return
	}
	var req struct {
		quoteReq
		Phone     string `json:"phone"`
		URL       string `json:"url"`
		StickerID string `json:"sticker_id"` // one from listStickers, instead of url
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || (req.URL == "") == (req.StickerID == "") {
		jsonError(w, "phone and either url or sticker_id required", http.StatusBadRequest)
		return
	}
	if req.StickerID != "" {
		var err error
		if data, err = h.mgr.StickerFile(r.Context(), r.PathValue("id"), req.StickerID); err != nil {
			stickerError(w, err)
			return
		}
	} else {
		resp, err := http.Get(req.URL)
		if err != nil {
			jsonError(w, "download failed: "+err.Error(), http.StatusBadRequest)
			return
		}
		defer resp.Body.Close()
		data, err = io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		if err != nil {
			jsonError(w, "failed to read sticker", http.StatusInternalServerError)
			return
		}
	}
	msgID, err := h.mgr.SendSticker(req.quote(r), r.PathValue("id"), req.Phone, data)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
}

func stickerError(w http.ResponseWriter, err error) {
	if errors.Is(err, whatsapp.ErrStickerNotFound) {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	jsonError(w, err.Error(), http.StatusInternalServerError)
}

func (h *handler) listStickers(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	stickers, err := h.mgr.Stickers(r.Context(), r.PathValue("id"))
	if err != nil {
		stickerError(w, err)
		return
	}
	jsonOK(w, stickers)
}

func (h *handler) getSticker(w http.ResponseWriter, r *http.Request) {
	data, err := h.mgr.StickerFile(r.Context(), r.PathValue("id"), r.PathValue("sticker"))
	if err != nil {
		stickerError(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=604800, immutable") // the ID is the hash of the file
	w.Write(data)
}

func (h *handler) sendLocation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		quoteReq
		Phone     string  `json:"phone"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Name      string  `json:"name"`
		Address   string  `json:"address"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" {
		jsonError(w, "phone, latitude, and longitude required", http.StatusBadRequest)
		return
	}
	msgID, err := h.mgr.SendLocation(req.quote(r), r.PathValue("id"), req.Phone, req.Latitude, req.Longitude, req.Name, req.Address)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
}

func (h *handler) sendContact(w http.ResponseWriter, r *http.Request) {
	var req struct {
		quoteReq
		Phone        string `json:"phone"`
		ContactName  string `json:"contact_name"`
		ContactPhone string `json:"contact_phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.ContactPhone == "" {
		jsonError(w, "phone, contact_name, and contact_phone required", http.StatusBadRequest)
		return
	}
	msgID, err := h.mgr.SendContact(req.quote(r), r.PathValue("id"), req.Phone, req.ContactName, req.ContactPhone)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
}

func (h *handler) sendPoll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		quoteReq
		Phone           string   `json:"phone"`
		Question        string   `json:"question"`
		Options         []string `json:"options"`
		SelectableCount uint32   `json:"selectable_count"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.Question == "" || len(req.Options) < 2 {
		jsonError(w, "phone, question, and at least 2 options required", http.StatusBadRequest)
		return
	}
	msgID, err := h.mgr.SendPoll(req.quote(r), r.PathValue("id"), req.Phone, req.Question, req.Options, req.SelectableCount)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
}

func (h *handler) sendPresence(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone  string `json:"phone"`
		Action string `json:"action"` // "composing" or "paused"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" {
		jsonError(w, "phone required", http.StatusBadRequest)
		return
	}
	composing := req.Action == "composing"
	if err := h.mgr.SetTyping(r.Context(), r.PathValue("id"), req.Phone, composing); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

// --- message ops ---

func (h *handler) revokeMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone     string `json:"phone"`
		MessageID string `json:"message_id"`
		Sender    string `json:"sender"` // empty = own message; set to revoke someone else's as group admin
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.MessageID == "" {
		jsonError(w, "phone and message_id required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.RevokeMessage(r.Context(), r.PathValue("id"), req.Phone, req.MessageID, req.Sender); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

func (h *handler) reactMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone     string `json:"phone"`
		MessageID string `json:"message_id"`
		Sender    string `json:"sender"`
		Emoji     string `json:"emoji"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.MessageID == "" {
		jsonError(w, "phone and message_id required", http.StatusBadRequest)
		return
	}
	if req.Sender == "" {
		req.Sender = req.Phone
	}
	if err := h.mgr.ReactMessage(r.Context(), r.PathValue("id"), req.Phone, req.MessageID, req.Sender, req.Emoji); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

func (h *handler) editMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone     string `json:"phone"`
		MessageID string `json:"message_id"`
		NewText   string `json:"new_text"`
		Message   string `json:"message"` // alias for new_text
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "phone, message_id, and new_text required", http.StatusBadRequest)
		return
	}
	if req.NewText == "" {
		req.NewText = req.Message
	}
	if req.Phone == "" || req.MessageID == "" || req.NewText == "" {
		jsonError(w, "phone, message_id, and new_text required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.EditMessage(r.Context(), r.PathValue("id"), req.Phone, req.MessageID, req.NewText); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

func (h *handler) downloadMedia(w http.ResponseWriter, r *http.Request) {
	data, mimeType, err := h.mgr.DownloadMedia(r.Context(), r.PathValue("id"), r.PathValue("msg_id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", mimeType)
	w.Write(data)
}

func (h *handler) messageInfo(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	info, err := h.mgr.MessageInfo(r.Context(), r.PathValue("id"), r.PathValue("msg_id"))
	if errors.Is(err, whatsapp.ErrNotSent) {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, info)
}

// --- group handlers ---

func (h *handler) getGroupInfo(w http.ResponseWriter, r *http.Request) {
	jid := r.URL.Query().Get("jid")
	if jid == "" {
		jsonError(w, "jid query parameter required", http.StatusBadRequest)
		return
	}
	info, err := h.mgr.GetGroupInfo(r.Context(), r.PathValue("id"), jid)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, info)
}

type createGroupReq struct {
	Name         string   `json:"name"`
	Subject      string   `json:"subject"` // alias for name
	Participants []string `json:"participants"`
}

func (h *handler) createGroup(w http.ResponseWriter, r *http.Request) {
	var req createGroupReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		req.Name = req.Subject
	}
	if req.Name == "" {
		jsonError(w, "name required", http.StatusBadRequest)
		return
	}
	info, err := h.mgr.CreateGroup(r.Context(), r.PathValue("id"), req.Name, req.Participants)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, info)
}

type updateGroupParticipantsReq struct {
	JID          string   `json:"jid"`
	Participants []string `json:"participants"`
	Phones       []string `json:"phones"` // alias for participants
	Action       string   `json:"action"`
}

func (h *handler) updateGroupParticipants(w http.ResponseWriter, r *http.Request) {
	var req updateGroupParticipantsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if len(req.Participants) == 0 {
		req.Participants = req.Phones
	}
	if req.JID == "" || len(req.Participants) == 0 || req.Action == "" {
		jsonError(w, "jid, participants, and action required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.UpdateGroupParticipants(r.Context(), r.PathValue("id"), req.JID, req.Participants, req.Action); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

type joinGroupReq struct {
	Link string `json:"link"`
}

func (h *handler) joinGroup(w http.ResponseWriter, r *http.Request) {
	var req joinGroupReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Link == "" {
		jsonError(w, "link required", http.StatusBadRequest)
		return
	}
	jid, err := h.mgr.JoinGroupWithLink(r.Context(), r.PathValue("id"), req.Link)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"jid": jid})
}

type leaveGroupReq struct {
	JID string `json:"jid"`
}

func (h *handler) leaveGroup(w http.ResponseWriter, r *http.Request) {
	var req leaveGroupReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.JID == "" {
		jsonError(w, "jid required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.LeaveGroup(r.Context(), r.PathValue("id"), req.JID); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

// --- user handlers ---

type getContactInfoReq struct {
	Phones []string `json:"phones"`
	Phone  string   `json:"phone"` // singular alias
}

func (h *handler) getContactInfo(w http.ResponseWriter, r *http.Request) {
	var req getContactInfoReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "phone or phones required", http.StatusBadRequest)
		return
	}
	if req.Phone != "" && len(req.Phones) == 0 {
		req.Phones = []string{req.Phone}
	}
	if len(req.Phones) == 0 {
		jsonError(w, "phone or phones required", http.StatusBadRequest)
		return
	}
	result, err := h.mgr.GetContactInfo(r.Context(), r.PathValue("id"), req.Phones)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, result)
}

type setUserBlockReq struct {
	Phone  string `json:"phone"`
	Action string `json:"action"` // "block" or "unblock"
}

func (h *handler) setUserBlock(w http.ResponseWriter, r *http.Request) {
	var req setUserBlockReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || (req.Action != "block" && req.Action != "unblock") {
		jsonError(w, "phone and action (block|unblock) required", http.StatusBadRequest)
		return
	}
	block := req.Action == "block"
	if err := h.mgr.SetUserBlock(r.Context(), r.PathValue("id"), req.Phone, block); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

type subscribePresenceReq struct {
	Phone string `json:"phone"`
}

func (h *handler) subscribePresence(w http.ResponseWriter, r *http.Request) {
	var req subscribePresenceReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" {
		jsonError(w, "phone required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.SubscribePresence(r.Context(), r.PathValue("id"), req.Phone); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "ok"})
}

// --- Scheduled messages ---

func (h *handler) createScheduled(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	var body struct {
		Phone       string    `json:"phone"`
		Message     string    `json:"message"`
		ScheduledAt time.Time `json:"scheduled_at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Phone == "" || body.Message == "" || body.ScheduledAt.IsZero() {
		jsonError(w, "phone, message, and scheduled_at required", http.StatusBadRequest)
		return
	}
	if body.ScheduledAt.Before(time.Now()) {
		jsonError(w, "scheduled_at must be in the future", http.StatusBadRequest)
		return
	}
	msg, err := h.mgr.ScheduleMessage(r.Context(), deviceID, body.Phone, body.Message, body.ScheduledAt)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(msg)
}

func (h *handler) listScheduled(w http.ResponseWriter, r *http.Request) {
	msgs, err := h.mgr.ListScheduledMessages(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if msgs == nil {
		msgs = []whatsapp.ScheduledMessage{}
	}
	jsonOK(w, map[string]any{"scheduled": msgs})
}

func (h *handler) cancelScheduled(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.CancelScheduledMessage(r.Context(), r.PathValue("id")); err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	jsonOK(w, map[string]any{"cancelled": true})
}

// --- Blast ---

func (h *handler) sendBlast(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Phones  []string `json:"phones"`
		Message string   `json:"message"`
		DelayMs int      `json:"delay_ms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Message == "" || len(body.Phones) == 0 {
		jsonError(w, "phones and message required", http.StatusBadRequest)
		return
	}
	results, err := h.mgr.SendBlast(r.Context(), r.PathValue("id"), body.Phones, body.Message, body.DelayMs)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"results": results})
}

// --- Star / Unstar ---

func (h *handler) starMessage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Phone     string `json:"phone"`
		MessageID string `json:"message_id"`
		Starred   bool   `json:"starred"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Phone == "" || body.MessageID == "" {
		jsonError(w, "phone and message_id required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.StarMessage(r.Context(), r.PathValue("id"), body.Phone, body.MessageID, body.Starred); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"starred": body.Starred})
}

// --- Status / Story ---

// Limits for the files of a status. WhatsApp takes photos and voice notes up to 16 MB.
const (
	maxStatusFile  = 16 << 20
	maxStatusVideo = 50 << 20
)

type statusBody struct {
	Text            string   `json:"text"`
	URL             string   `json:"url"`
	Caption         string   `json:"caption"`
	BackgroundColor uint32   `json:"background_color"`
	Only            []string `json:"only"`
	Except          []string `json:"except"`
}

// sendStatus posts a status of one kind: text, image, video or audio.
func (h *handler) sendStatus(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		post, err := readStatus(w, r, kind)
		if err != nil {
			jsonError(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !h.knownDevice(w, r) {
			return
		}
		id, err := h.mgr.PostStatus(r.Context(), r.PathValue("id"), post)
		if err != nil {
			code := http.StatusInternalServerError
			if invalid := whatsapp.InvalidStatus(""); errors.As(err, &invalid) {
				code = http.StatusBadRequest
			}
			jsonError(w, err.Error(), code)
			return
		}
		jsonOK(w, map[string]any{"sent": true, "message_id": id})
	}
}

// readStatus reads a JSON body, or a form with the file, and downloads the file of a link.
func readStatus(w http.ResponseWriter, r *http.Request, kind string) (whatsapp.StatusPost, error) {
	var body statusBody
	var source io.Reader
	limit := maxStatusFile
	if kind == "video" {
		limit = maxStatusVideo
	}
	tooLarge := fmt.Errorf("the file can be at most %d MB", limit>>20)
	if kind != "text" && strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, int64(limit)+1<<20)
		if err := r.ParseMultipartForm(maxStatusFile); err != nil {
			if limited := (*http.MaxBytesError)(nil); errors.As(err, &limited) {
				return whatsapp.StatusPost{}, tooLarge
			}
			return whatsapp.StatusPost{}, errors.New("failed to parse form")
		}
		defer r.MultipartForm.RemoveAll()
		file, _, err := r.FormFile("file")
		if err != nil {
			return whatsapp.StatusPost{}, errors.New("file required")
		}
		defer file.Close()
		source, body.Caption = file, r.FormValue("caption")
		if value := r.FormValue("background_color"); value != "" {
			color, err := strconv.ParseUint(value, 10, 32)
			if err != nil {
				return whatsapp.StatusPost{}, errors.New("background_color must be a number")
			}
			body.BackgroundColor = uint32(color)
		}
		body.Only, body.Except = formList(r, "only"), formList(r, "except")
	} else if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		// Never post when a list of people could not be read.
		return whatsapp.StatusPost{}, errors.New("invalid body")
	}
	post := whatsapp.StatusPost{
		Kind: kind, Text: body.Caption, Background: body.BackgroundColor,
		Audience: whatsapp.StatusAudience{Only: body.Only, Except: body.Except},
	}
	if kind == "text" {
		if post.Text = body.Text; post.Text == "" {
			return post, errors.New("text required")
		}
		return post, nil
	}
	if source == nil {
		if body.URL == "" {
			return post, errors.New("url required")
		}
		resp, err := http.Get(body.URL)
		if err != nil {
			return post, fmt.Errorf("download failed: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return post, fmt.Errorf("download failed: %s", resp.Status)
		}
		source = resp.Body
	}
	var err error
	if post.Data, err = io.ReadAll(io.LimitReader(source, int64(limit)+1)); err != nil {
		return post, errors.New("failed to read the file")
	}
	if len(post.Data) > limit {
		return post, tooLarge
	}
	return post, nil
}

// formList reads a repeated or comma-separated form field, or nil when it isn't there.
func formList(r *http.Request, name string) []string {
	values, ok := r.MultipartForm.Value[name]
	if !ok {
		return nil
	}
	list := []string{}
	for _, value := range values {
		for item := range strings.SplitSeq(value, ",") {
			if item = strings.TrimSpace(item); item != "" {
				list = append(list, item)
			}
		}
	}
	return list
}

func (h *handler) statusAudience(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	privacy, err := h.mgr.StatusPrivacy(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, privacy)
}

func (h *handler) listStatuses(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	statuses, err := h.mgr.Statuses(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"statuses": statuses})
}

func (h *handler) deleteStatus(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	err := h.mgr.DeleteStatus(r.Context(), r.PathValue("id"), r.PathValue("status"))
	if errors.Is(err, whatsapp.ErrStatusNotFound) {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"deleted": true})
}

// --- Newsletter ---

func (h *handler) listNewsletters(w http.ResponseWriter, r *http.Request) {
	list, err := h.mgr.GetSubscribedNewsletters(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, list)
}

func (h *handler) getNewsletter(w http.ResponseWriter, r *http.Request) {
	info, err := h.mgr.GetNewsletterInfo(r.Context(), r.PathValue("id"), r.PathValue("jid"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, info)
}

func (h *handler) followNewsletter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JID    string `json:"jid"`
		Follow bool   `json:"follow"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.JID == "" {
		jsonError(w, "jid required", http.StatusBadRequest)
		return
	}
	var err error
	if body.Follow {
		err = h.mgr.FollowNewsletter(r.Context(), r.PathValue("id"), body.JID)
	} else {
		err = h.mgr.UnfollowNewsletter(r.Context(), r.PathValue("id"), body.JID)
	}
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"follow": body.Follow})
}

func (h *handler) muteNewsletter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JID   string `json:"jid"`
		Muted bool   `json:"muted"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.JID == "" {
		jsonError(w, "jid required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.ToggleNewsletterMute(r.Context(), r.PathValue("id"), body.JID, body.Muted); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"muted": body.Muted})
}

// --- Per-device Proxy ---

func (h *handler) getDeviceProxy(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	proxyURL, err := h.mgr.GetDeviceProxy(r.Context(), deviceID)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"device_id": deviceID, "proxy_url": proxyURL})
}

func (h *handler) setDeviceProxy(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	var body struct {
		ProxyURL string `json:"proxy_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if body.ProxyURL == "" {
		if err := h.mgr.RemoveDeviceProxy(r.Context(), deviceID); err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		jsonOK(w, map[string]string{"device_id": deviceID, "proxy_url": ""})
		return
	}
	if err := h.mgr.SetDeviceProxy(r.Context(), deviceID, body.ProxyURL); err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	jsonOK(w, map[string]string{"device_id": deviceID, "proxy_url": body.ProxyURL})
}

// --- Per-device API key handlers ---

func (h *handler) createDeviceKey(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	var body struct {
		Label string `json:"label"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	key, err := h.mgr.CreateDeviceKey(r.Context(), deviceID, body.Label)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, map[string]string{
		"key":       key,
		"device_id": deviceID,
		"label":     body.Label,
	})
}

func (h *handler) listDeviceKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := h.mgr.ListDeviceKeys(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if keys == nil {
		keys = []whatsapp.DeviceKey{}
	}
	jsonOK(w, map[string]any{"keys": keys})
}

func (h *handler) revokeDeviceKey(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.RevokeDeviceKey(r.Context(), r.PathValue("key")); err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	jsonOK(w, map[string]bool{"revoked": true})
}

// --- Message actions ---

func (h *handler) sendMention(w http.ResponseWriter, r *http.Request) {
	var body struct {
		quoteReq
		GroupJID string   `json:"group_jid"`
		Message  string   `json:"message"`
		Mentions []string `json:"mentions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.GroupJID == "" || body.Message == "" {
		jsonError(w, "group_jid and message required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.SendMention(body.quote(r), r.PathValue("id"), body.GroupJID, body.Message, body.Mentions); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"sent": true})
}

func (h *handler) forwardMessage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MessageID string `json:"message_id"`
		To        string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.MessageID == "" || body.To == "" {
		jsonError(w, "message_id and to required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.ForwardMessage(r.Context(), r.PathValue("id"), body.MessageID, body.To); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"forwarded": true})
}

func (h *handler) pinMessage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Phone     string `json:"phone"`
		MessageID string `json:"message_id"`
		Pinned    bool   `json:"pinned"`
		Duration  int    `json:"duration"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Phone == "" || body.MessageID == "" {
		jsonError(w, "phone and message_id required", http.StatusBadRequest)
		return
	}
	if body.Duration == 0 {
		body.Duration = 86400
	}
	if err := h.mgr.PinMessage(r.Context(), r.PathValue("id"), body.Phone, body.MessageID, body.Pinned, body.Duration); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"pinned": body.Pinned})
}

func (h *handler) sendButtons(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Phone   string                   `json:"phone"`
		Body    string                   `json:"body"`
		Footer  string                   `json:"footer"`
		Buttons []whatsapp.ButtonItem    `json:"buttons"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Phone == "" || body.Body == "" || len(body.Buttons) == 0 {
		jsonError(w, "phone, body, and buttons required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.SendButtons(r.Context(), r.PathValue("id"), body.Phone, body.Body, body.Footer, body.Buttons); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"sent": true, "note": "buttons are experimental and may not display on all WhatsApp versions"})
}

// --- Message Queue ---

func (h *handler) enqueueMessage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Phone   string `json:"phone"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Phone == "" || body.Message == "" {
		jsonError(w, "phone and message required", http.StatusBadRequest)
		return
	}
	msg, err := h.mgr.EnqueueMessage(r.Context(), r.PathValue("id"), body.Phone, body.Message)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, msg)
}

func (h *handler) listQueued(w http.ResponseWriter, r *http.Request) {
	msgs, err := h.mgr.ListQueuedMessages(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if msgs == nil {
		msgs = []whatsapp.QueuedMessage{}
	}
	jsonOK(w, map[string]any{"queued": msgs})
}

func (h *handler) cancelQueued(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.CancelQueuedMessage(r.Context(), r.PathValue("id")); err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}
	jsonOK(w, map[string]any{"cancelled": true})
}

// --- Profile & settings ---

func (h *handler) getProfilePicture(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	url, err := h.mgr.GetProfilePicture(r.Context(), r.PathValue("id"), query.Get("phone"), query.Get("preview") == "true")
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"url": url})
}

func (h *handler) setProfilePhoto(w http.ResponseWriter, r *http.Request) {
	data, err := imageBytes(r)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.mgr.SetProfilePhoto(r.Context(), r.PathValue("id"), data); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]bool{"updated": true})
}

func (h *handler) setAbout(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	if err := h.mgr.SetAbout(r.Context(), r.PathValue("id"), body.Text); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]bool{"updated": true})
}

func (h *handler) getBlocklist(w http.ResponseWriter, r *http.Request) {
	list, err := h.mgr.GetBlocklist(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if list == nil {
		list = []string{}
	}
	jsonOK(w, map[string]any{"blocked": list})
}

// --- Privacy settings ---

func (h *handler) getPrivacySettings(w http.ResponseWriter, r *http.Request) {
	s, err := h.mgr.GetPrivacySettings(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{
		"last_seen":     string(s.LastSeen),
		"profile":       string(s.Profile),
		"status":        string(s.Status),
		"online":        string(s.Online),
		"read_receipts": string(s.ReadReceipts),
		"group_add":     string(s.GroupAdd),
		"call_add":      string(s.CallAdd),
		"messages":      string(s.Messages),
	})
}

func (h *handler) setPrivacySettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LastSeen     string `json:"last_seen"`
		Profile      string `json:"profile"`
		Status       string `json:"status"`
		Online       string `json:"online"`
		ReadReceipts string `json:"read_receipts"`
		GroupAdd     string `json:"group_add"`
		CallAdd      string `json:"call_add"`
		Messages     string `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	type ptype = watypes.PrivacySettingType
	type pval = watypes.PrivacySetting
	settings := map[ptype]pval{}
	if body.LastSeen != "" {
		settings[watypes.PrivacySettingTypeLastSeen] = pval(body.LastSeen)
	}
	if body.Profile != "" {
		settings[watypes.PrivacySettingTypeProfile] = pval(body.Profile)
	}
	if body.Status != "" {
		settings[watypes.PrivacySettingTypeStatus] = pval(body.Status)
	}
	if body.Online != "" {
		settings[watypes.PrivacySettingTypeOnline] = pval(body.Online)
	}
	if body.ReadReceipts != "" {
		settings[watypes.PrivacySettingTypeReadReceipts] = pval(body.ReadReceipts)
	}
	if body.GroupAdd != "" {
		settings[watypes.PrivacySettingTypeGroupAdd] = pval(body.GroupAdd)
	}
	if body.CallAdd != "" {
		settings[watypes.PrivacySettingTypeCallAdd] = pval(body.CallAdd)
	}
	if body.Messages != "" {
		settings[watypes.PrivacySettingTypeMessages] = pval(body.Messages)
	}
	if len(settings) == 0 {
		jsonError(w, "at least one privacy field required", http.StatusBadRequest)
		return
	}

	updated, err := h.mgr.SetPrivacySettings(r.Context(), r.PathValue("id"), settings)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{
		"last_seen":     string(updated.LastSeen),
		"profile":       string(updated.Profile),
		"status":        string(updated.Status),
		"online":        string(updated.Online),
		"read_receipts": string(updated.ReadReceipts),
		"group_add":     string(updated.GroupAdd),
		"call_add":      string(updated.CallAdd),
		"messages":      string(updated.Messages),
	})
}

// --- Group settings ---

func (h *handler) listJoinedGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := h.mgr.GetJoinedGroups(r.Context(), r.PathValue("id"))
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]any{"groups": groups})
}

func (h *handler) setGroupName(w http.ResponseWriter, r *http.Request) {
	var body struct {
		GroupJID string `json:"group_jid"`
		Name     string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.GroupJID == "" || body.Name == "" {
		jsonError(w, "group_jid and name required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.SetGroupName(r.Context(), r.PathValue("id"), body.GroupJID, body.Name); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]bool{"updated": true})
}

func (h *handler) setGroupDescription(w http.ResponseWriter, r *http.Request) {
	var body struct {
		GroupJID    string `json:"group_jid"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.GroupJID == "" {
		jsonError(w, "group_jid required", http.StatusBadRequest)
		return
	}
	if err := h.mgr.SetGroupDescription(r.Context(), r.PathValue("id"), body.GroupJID, body.Description); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]bool{"updated": true})
}

func (h *handler) setGroupIcon(w http.ResponseWriter, r *http.Request) {
	groupJID := r.URL.Query().Get("group_jid")
	if groupJID == "" {
		groupJID = r.FormValue("group_jid")
	}
	if groupJID == "" {
		jsonError(w, "group_jid required", http.StatusBadRequest)
		return
	}
	data, err := imageBytes(r)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.mgr.SetGroupIcon(r.Context(), r.PathValue("id"), groupJID, data); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]bool{"updated": true})
}

func (h *handler) setGroupSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		GroupJID string `json:"group_jid"`
		Announce *bool  `json:"announce,omitempty"`
		Locked   *bool  `json:"locked,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.GroupJID == "" {
		jsonError(w, "group_jid required", http.StatusBadRequest)
		return
	}
	if body.Announce != nil {
		if err := h.mgr.SetGroupAnnounce(r.Context(), r.PathValue("id"), body.GroupJID, *body.Announce); err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if body.Locked != nil {
		if err := h.mgr.SetGroupLocked(r.Context(), r.PathValue("id"), body.GroupJID, *body.Locked); err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	jsonOK(w, map[string]bool{"updated": true})
}

func (h *handler) getGroupInviteLink(w http.ResponseWriter, r *http.Request) {
	groupJID := r.URL.Query().Get("group_jid")
	if groupJID == "" {
		jsonError(w, "group_jid required", http.StatusBadRequest)
		return
	}
	reset := r.URL.Query().Get("reset") == "true"
	link, err := h.mgr.GetGroupInviteLink(r.Context(), r.PathValue("id"), groupJID, reset)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"link": link})
}

// imageBytes reads image data from multipart form file, URL, or base64 JSON body.
func imageBytes(r *http.Request) ([]byte, error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			return nil, fmt.Errorf("failed to parse form")
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			return nil, fmt.Errorf("file required")
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, 10<<20))
	}
	var body struct {
		Image string `json:"image"` // base64
		URL   string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("invalid body")
	}
	if body.URL != "" {
		resp, err := http.Get(body.URL)
		if err != nil {
			return nil, fmt.Errorf("download failed: %v", err)
		}
		defer resp.Body.Close()
		return io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	}
	if body.Image == "" {
		return nil, fmt.Errorf("file, url, or image (base64) required")
	}
	return base64.StdEncoding.DecodeString(body.Image)
}

// sendImage and sendVideo are semantic aliases for sendMedia —
// MIME type is detected automatically; they accept the same payload.
func (h *handler) sendImage(w http.ResponseWriter, r *http.Request) { h.sendMedia(w, r) }
func (h *handler) sendVideo(w http.ResponseWriter, r *http.Request) { h.sendMedia(w, r) }

func (h *handler) sendAudio(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		h.sendAudioUpload(w, r)
		return
	}
	var req struct {
		quoteReq
		Phone string `json:"phone"`
		URL   string `json:"url"`
		PTT   bool   `json:"ptt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.URL == "" {
		jsonError(w, "phone and url required", http.StatusBadRequest)
		return
	}
	msgID, err := h.mgr.SendAudio(req.quote(r), r.PathValue("id"), req.Phone, req.URL, req.PTT)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
}

func (h *handler) sendAudioUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		jsonError(w, "failed to parse form", http.StatusBadRequest)
		return
	}
	phone := r.FormValue("phone")
	if phone == "" {
		jsonError(w, "phone required", http.StatusBadRequest)
		return
	}
	ptt := r.FormValue("ptt") == "true"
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
	msgID, err := h.mgr.SendAudioData(formQuote(r), r.PathValue("id"), phone, data, mimeType, ptt)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
}

func (h *handler) sendDocument(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		h.sendDocumentUpload(w, r)
		return
	}
	var req struct {
		quoteReq
		Phone    string `json:"phone"`
		URL      string `json:"url"`
		Filename string `json:"filename"`
		Caption  string `json:"caption"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Phone == "" || req.URL == "" {
		jsonError(w, "phone and url required", http.StatusBadRequest)
		return
	}
	msgID, err := h.mgr.SendDocument(req.quote(r), r.PathValue("id"), req.Phone, req.URL, req.Filename, req.Caption)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
}

func (h *handler) sendDocumentUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		jsonError(w, "failed to parse form", http.StatusBadRequest)
		return
	}
	phone := r.FormValue("phone")
	if phone == "" {
		jsonError(w, "phone required", http.StatusBadRequest)
		return
	}
	caption := r.FormValue("caption")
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
	filename := r.FormValue("filename")
	if filename == "" {
		filename = header.Filename
	}
	msgID, err := h.mgr.SendDocumentData(formQuote(r), r.PathValue("id"), phone, data, mimeType, filename, caption)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": msgID})
}

func (h *handler) serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(buildOpenAPISpec())
}

func (h *handler) serveDocs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, swaggerHTML)
}

const swaggerHTML = `<!DOCTYPE html>
<html>
<head>
  <title>Relix API Docs</title>
  <meta charset="utf-8"/>
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <link rel="stylesheet" type="text/css" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  <style>
    body { margin: 0; }
    .swagger-ui .topbar { background: #1b1b2f; }
    .swagger-ui .topbar .topbar-wrapper .link span { display: none; }
    .swagger-ui .topbar .topbar-wrapper .link::after { content: "Relix API"; color: #fff; font-weight: 700; font-size: 1rem; }
  </style>
</head>
<body>
<div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-standalone-preset.js"></script>
<script>
SwaggerUIBundle({
  url: "/openapi.json",
  dom_id: '#swagger-ui',
  presets: [SwaggerUIBundle.presets.apis, SwaggerUIStandalonePreset],
  plugins: [SwaggerUIBundle.plugins.DownloadUrl],
  layout: "StandaloneLayout"
});
</script>
</body>
</html>`

func jsonOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
