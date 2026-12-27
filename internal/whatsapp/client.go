package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

type Client struct {
	wac        *whatsmeow.Client
	webhookURL string

	mu       sync.RWMutex
	latestQR string
}

func New(ctx context.Context, dbPath, webhookURL string) (*Client, error) {
	container, err := sqlstore.New(ctx, "sqlite", "file:"+dbPath+"?_foreign_keys=on", waLog.Noop)
	if err != nil {
		return nil, err
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, err
	}

	wac := whatsmeow.NewClient(deviceStore, waLog.Noop)
	c := &Client{wac: wac, webhookURL: webhookURL}
	wac.AddEventHandler(c.handleEvent)
	return c, nil
}

func (c *Client) Connect(ctx context.Context) error {
	if c.wac.Store.ID == nil {
		qrChan, _ := c.wac.GetQRChannel(ctx)
		if err := c.wac.Connect(); err != nil {
			return err
		}
		go func() {
			for evt := range qrChan {
				if evt.Event == "code" {
					c.mu.Lock()
					c.latestQR = evt.Code
					c.mu.Unlock()
					slog.Info("QR code updated — scan at /api/qr")
				} else if evt.Event == "success" {
					c.mu.Lock()
					c.latestQR = ""
					c.mu.Unlock()
					slog.Info("WhatsApp linked successfully")
				}
			}
		}()
		return nil
	}
	return c.wac.Connect()
}

func (c *Client) Disconnect() {
	c.wac.Disconnect()
}

func (c *Client) GetQR() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latestQR
}

type Status struct {
	Connected bool   `json:"connected"`
	LoggedIn  bool   `json:"logged_in"`
	QRPending bool   `json:"qr_pending"`
	Phone     string `json:"phone,omitempty"`
}

func (c *Client) Status() Status {
	c.mu.RLock()
	qr := c.latestQR
	c.mu.RUnlock()

	s := Status{
		Connected: c.wac.IsConnected(),
		LoggedIn:  c.wac.IsLoggedIn(),
		QRPending: qr != "",
	}
	if c.wac.Store.ID != nil {
		s.Phone = c.wac.Store.ID.User
	}
	return s
}

func (c *Client) SendText(ctx context.Context, phone, text string) error {
	jid := types.NewJID(phone, types.DefaultUserServer)
	_, err := c.wac.SendMessage(ctx, jid, &waE2E.Message{
		Conversation: proto.String(text),
	})
	return err
}

type webhookPayload struct {
	Event     string    `json:"event"`
	Timestamp time.Time `json:"timestamp"`
	From      string    `json:"from"`
	PushName  string    `json:"push_name"`
	Message   string    `json:"message"`
	IsGroup   bool      `json:"is_group"`
}

func (c *Client) handleEvent(evt interface{}) {
	switch v := evt.(type) {
	case *events.Message:
		if v.Info.IsFromMe || c.webhookURL == "" {
			return
		}
		text := ""
		if v.Message.GetConversation() != "" {
			text = v.Message.GetConversation()
		} else if v.Message.GetExtendedTextMessage() != nil {
			text = v.Message.GetExtendedTextMessage().GetText()
		}
		if text == "" {
			return
		}
		go c.postWebhook(webhookPayload{
			Event:     "message",
			Timestamp: v.Info.Timestamp,
			From:      v.Info.Sender.User,
			PushName:  v.Info.PushName,
			Message:   text,
			IsGroup:   v.Info.IsGroup,
		})
	}
}

func (c *Client) postWebhook(payload webhookPayload) {
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	resp, err := http.Post(c.webhookURL, "application/json", bytes.NewReader(body))
	if err != nil {
		slog.Warn("webhook delivery failed", "err", err)
		return
	}
	resp.Body.Close()
}
