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
	Event    string    `json:"event"`
	DeviceID string    `json:"device_id"`
	From     string    `json:"from"`
	PushName string    `json:"push_name"`
	Message  string    `json:"message"`
	IsGroup  bool      `json:"is_group"`
	Time     time.Time `json:"time"`
}

func (d *device) handleEvent(evt interface{}) {
	switch v := evt.(type) {
	case *events.Message:
		if v.Info.IsFromMe || d.webhookURL == "" {
			return
		}
		text := v.Message.GetConversation()
		if text == "" {
			if ext := v.Message.GetExtendedTextMessage(); ext != nil {
				text = ext.GetText()
			}
		}
		if text == "" {
			return
		}
		go d.postWebhook(webhookPayload{
			Event:    "message",
			DeviceID: d.id,
			From:     v.Info.Sender.User,
			PushName: v.Info.PushName,
			Message:  text,
			IsGroup:  v.Info.IsGroup,
			Time:     v.Info.Timestamp,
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
