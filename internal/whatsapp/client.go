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

func (d *device) postWebhook(payload webhookPayload) {
	body, _ := json.Marshal(payload)
	resp, err := http.Post(d.webhookURL, "application/json", bytes.NewReader(body))
	if err != nil {
		slog.Warn("webhook failed", "err", err)
		return
	}
	resp.Body.Close()
}
