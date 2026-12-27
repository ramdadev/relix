package whatsapp

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
)

type device struct {
	id         string
	wac        *whatsmeow.Client
	webhookURL string
	qrMu       sync.RWMutex
	latestQR   string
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
		if v.Info.IsFromMe || d.webhookURL == "" {
			return
		}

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

		go d.postWebhook(payload)

	case *events.Presence:
		if d.webhookURL == "" {
			return
		}
		avail := !v.Unavailable
		go d.postWebhook(webhookPayload{
			Event:     "presence",
			DeviceID:  d.id,
			From:      v.From.User,
			Available: &avail,
			Time:      time.Now(),
		})
	}
}

var webhookRetryDelays = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

func (d *device) postWebhook(payload webhookPayload) {
	body, _ := json.Marshal(payload)

	for attempt := 0; ; attempt++ {
		resp, err := http.Post(d.webhookURL, "application/json", bytes.NewReader(body))
		if err == nil {
			code := resp.StatusCode
			resp.Body.Close()
			if code < 500 {
				return
			}
			slog.Warn("webhook server error", "attempt", attempt+1, "status", code)
		} else {
			slog.Warn("webhook request failed", "attempt", attempt+1, "err", err)
		}

		if attempt >= len(webhookRetryDelays) {
			slog.Error("webhook gave up after retries", "url", d.webhookURL)
			return
		}
		time.Sleep(webhookRetryDelays[attempt])
	}
}
