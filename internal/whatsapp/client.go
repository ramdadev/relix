package whatsapp

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"text/template"
	"time"

	"github.com/matramdans/relix/internal/ai"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type chatHistory struct {
	turns      []ai.Turn
	lastActive time.Time
}

type device struct {
	mgr             *Manager
	id              string
	label           string // guarded by Manager.mu
	wac             *whatsmeow.Client
	webhookURL      string
	webhookSecret   string
	webhookTemplate *template.Template // nil = use default JSON
	webhookEvents   map[string]bool    // nil = all events allowed
	broadcast       func([]byte)
	qrMu            sync.RWMutex
	latestQR        string
	msgMu           sync.RWMutex
	msgCache        map[string]*events.Message
	histMu          sync.Mutex
	history         map[string]*chatHistory // chat key -> history
	askMu           sync.Mutex
	asked           map[string]historyRequest // what the phone was asked for, by request ID
	askPhone        func(ctx context.Context, oldest *types.MessageInfo) (requestID string, err error)
	aiReply         func(d *device, chat, sender types.JID, id, text string)
	chatwootPost    func(ctx context.Context, phone, pushName, message string)
	n8nPost         func(ctx context.Context, from, pushName, messageID, message string, ts time.Time)
}

type webhookPayload struct {
	Event     string    `json:"event"`
	MessageID string    `json:"message_id,omitempty"`
	DeviceID  string    `json:"device_id"`
	From      string    `json:"from"`
	Chat      string    `json:"chat,omitempty"`   // full JID of the chat; the group for group messages
	Sender    string    `json:"sender,omitempty"` // full JID of the sender
	PushName  string    `json:"push_name,omitempty"`
	Message   string    `json:"message,omitempty"`
	MediaType string    `json:"media_type,omitempty"` // image, audio, video, document
	MediaMime string    `json:"media_mime,omitempty"`
	Caption   string    `json:"caption,omitempty"`
	IsGroup   bool      `json:"is_group,omitempty"`
	Available *bool     `json:"available,omitempty"` // presence events only
	Time      time.Time `json:"time"`
}

func (d *device) handleEvent(evt interface{}) {
	switch v := evt.(type) {
	case *events.Message:
		if v.Info.IsFromMe { // sent from the phone or another linked device
			d.record(context.Background(), v)
			return
		}

		d.msgMu.Lock()
		if d.msgCache == nil {
			d.msgCache = make(map[string]*events.Message)
		}
		d.msgCache[v.Info.ID] = v
		if len(d.msgCache) > 200 {
			for k := range d.msgCache {
				delete(d.msgCache, k)
				break
			}
		}
		d.msgMu.Unlock()
		d.record(context.Background(), v)

		sender := d.phoneJID(v.Info.Sender, v.Info.SenderAlt)
		payload := webhookPayload{
			Event:     "message",
			MessageID: v.Info.ID,
			DeviceID:  d.id,
			From:      sender.User,
			Chat:      d.phoneJID(v.Info.Chat, v.Info.SenderAlt).String(),
			Sender:    sender.String(),
			PushName:  v.Info.PushName,
			IsGroup:   v.Info.IsGroup,
			Time:      v.Info.Timestamp,
		}

		msg := v.Message

		// text
		if text := msg.GetConversation(); text != "" {
			payload.Message = text
		} else if ext := msg.GetExtendedTextMessage(); ext != nil {
			payload.Message = ext.GetText()
		}

		// image
		if img := msg.GetImageMessage(); img != nil {
			payload.MediaType = "image"
			payload.MediaMime = img.GetMimetype()
			payload.Caption = img.GetCaption()
		}

		// audio / voice note
		if audio := msg.GetAudioMessage(); audio != nil {
			payload.MediaType = "audio"
			payload.MediaMime = audio.GetMimetype()
		}

		// video
		if vid := msg.GetVideoMessage(); vid != nil {
			payload.MediaType = "video"
			payload.MediaMime = vid.GetMimetype()
			payload.Caption = vid.GetCaption()
		}

		// document
		if doc := msg.GetDocumentMessage(); doc != nil {
			payload.MediaType = "document"
			payload.MediaMime = doc.GetMimetype()
			payload.Caption = doc.GetCaption()
		}

		if payload.Message == "" && payload.MediaType == "" {
			return
		}

		data, _ := json.Marshal(payload)
		if d.broadcast != nil {
			d.broadcast(data)
		}
		metricMessagesReceived.WithLabelValues(d.id).Inc()
		if d.webhookURL != "" {
			go d.postWebhook(payload, data)
		}

		if d.chatwootPost != nil && payload.Message != "" {
			go d.chatwootPost(context.Background(), payload.From, payload.PushName, payload.Message)
		}

		if d.n8nPost != nil && payload.Message != "" {
			go d.n8nPost(context.Background(), payload.From, payload.PushName, payload.MessageID, payload.Message, payload.Time)
		}

		if d.aiReply != nil && payload.Message != "" {
			chat := sender
			if v.Info.IsGroup {
				chat = v.Info.Chat.ToNonAD()
			}
			go d.aiReply(d, chat, sender, v.Info.ID, payload.Message)
		}

	case *events.Presence:
		avail := !v.Unavailable
		presencePayload := webhookPayload{
			Event:     "presence",
			DeviceID:  d.id,
			From:      d.phoneJID(v.From, types.EmptyJID).User,
			Available: &avail,
			Time:      time.Now(),
		}
		data, _ := json.Marshal(presencePayload)
		if d.broadcast != nil {
			d.broadcast(data)
		}
		if d.webhookURL != "" {
			go d.postWebhook(presencePayload, data)
		}

	default:
		d.handleHistoryEvent(evt)
	}
}

// phoneJID swaps a hidden WhatsApp ID (LID) for the phone number behind it. alt is the
// alternative address WhatsApp sent along, if any. Returns the LID when the number is unknown.
func (d *device) phoneJID(jid, alt types.JID) types.JID {
	jid = jid.ToNonAD()
	if jid.Server != types.HiddenUserServer {
		return jid
	}
	if alt.Server == types.DefaultUserServer {
		return alt.ToNonAD()
	}
	if pn, err := d.wac.Store.LIDs.GetPNForLID(context.Background(), jid); err == nil && !pn.IsEmpty() {
		return pn.ToNonAD()
	}
	return jid
}

var webhookRetryDelays = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

func (d *device) postWebhook(payload webhookPayload, defaultBody []byte) {
	if len(d.webhookEvents) > 0 && !d.webhookEvents[payload.Event] {
		return // event type filtered out by config
	}
	body := defaultBody
	if d.webhookTemplate != nil {
		var buf bytes.Buffer
		if err := d.webhookTemplate.Execute(&buf, payload); err == nil {
			body = buf.Bytes()
		} else {
			slog.Warn("webhook template render failed, using default JSON", "err", err)
		}
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequest(http.MethodPost, d.webhookURL, bytes.NewReader(body))
		if err != nil {
			slog.Error("webhook request build failed", "err", err)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		if d.webhookSecret != "" {
			mac := hmac.New(sha256.New, []byte(d.webhookSecret))
			mac.Write(body)
			req.Header.Set("X-Relix-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		}
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			code := resp.StatusCode
			resp.Body.Close()
			if code < 500 {
				metricWebhookDeliveries.WithLabelValues(d.id, "success").Inc()
				return
			}
			slog.Warn("webhook server error", "attempt", attempt+1, "status", code)
		} else {
			slog.Warn("webhook request failed", "attempt", attempt+1, "err", err)
		}

		if attempt >= len(webhookRetryDelays) {
			slog.Error("webhook gave up after retries", "url", d.webhookURL)
			metricWebhookDeliveries.WithLabelValues(d.id, "failed").Inc()
			return
		}
		time.Sleep(webhookRetryDelays[attempt])
	}
}
