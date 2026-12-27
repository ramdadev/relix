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
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type chatHistory struct {
	turns      []ai.Turn
	lastActive time.Time
}

type device struct {
	id              string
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
	aiReply         func(ctx context.Context, d *device, from string, isGroup bool, msg string) (string, error)
	chatwootPost    func(ctx context.Context, phone, pushName, message string)
	n8nPost         func(ctx context.Context, from, pushName, messageID, message string, ts time.Time)
}

type webhookPayload struct {
	Event     string    `json:"event"`
	MessageID string    `json:"message_id,omitempty"`
	DeviceID  string    `json:"device_id"`
	From      string    `json:"from"`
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
		if v.Info.IsFromMe {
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

		payload := webhookPayload{
			Event:     "message",
			MessageID: v.Info.ID,
			DeviceID:  d.id,
			From:      v.Info.Sender.User,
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
			go func(from string, isGroup bool, text string) {
				reply, err := d.aiReply(context.Background(), d, from, isGroup, text)
				if err != nil || reply == "" {
					if err != nil {
						slog.Warn("ai reply error", "err", err)
					}
					return
				}
				jid := types.NewJID(from, types.DefaultUserServer)
				_, err = d.wac.SendMessage(context.Background(), jid, &waE2E.Message{
					Conversation: proto.String(reply),
				})
				if err != nil {
					slog.Warn("ai reply send error", "err", err)
				}
			}(v.Info.Sender.User, v.Info.IsGroup, payload.Message)
		}

	case *events.Presence:
		avail := !v.Unavailable
		presencePayload := webhookPayload{
			Event:     "presence",
			DeviceID:  d.id,
			From:      v.From.User,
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
	}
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
