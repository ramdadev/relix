package whatsapp

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/matramdans/relix/internal/ai"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type chatHistory struct {
	turns      []ai.Turn
	lastActive time.Time
}

type device struct {
	mgr        *Manager
	id         string
	label      string // guarded by Manager.mu
	wac        *whatsmeow.Client
	ownWebhook atomic.Pointer[string] // nil or "" = defaultWebhook
	broadcast  func([]byte)
	webhooks   serviceLog
	connection connectionLog
	missed     *catchUp
	handling   atomic.Int32 // events being handled right now
	qrMu       sync.RWMutex
	latestQR   string
	msgMu      sync.RWMutex
	msgCache   map[string]*events.Message
	histMu     sync.Mutex
	history    map[string]*chatHistory // chat key -> history
	waiting    map[string]waitingReply // chat key -> messages the AI has yet to answer; guarded by histMu
	askMu      sync.Mutex
	asked      map[string]historyRequest // what the phone was asked for, by request ID
	askPhone   func(ctx context.Context, oldest *types.MessageInfo) (requestID string, err error)
	aiReply    func(d *device, chat, sender types.JID, id, text string)
	// What goes to WhatsApp's servers for messages and their files; tests replace these.
	online         func() bool
	findOnWhatsApp func(ctx context.Context, phones []string) ([]types.IsOnWhatsAppResponse, error)
	transmit       func(ctx context.Context, to types.JID, msg *waE2E.Message) (whatsmeow.SendResponse, error)
	upload         func(ctx context.Context, data []byte, kind whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
	download       func(ctx context.Context, msg *waE2E.Message) ([]byte, error)
	changeState    func(ctx context.Context, patch appstate.PatchInfo) error
	receiptMu      sync.Mutex
	receipts       map[string]earlyReceipt   // by message ID; guarded by receiptMu
	groupReceipts  map[string][]groupReceipt // the same for groups
	groupMembers   func(ctx context.Context, group types.JID) ([]types.JID, error)
	stickers       stickerState
	phoneStickers  func(ctx context.Context) ([]*events.AppState, error)
	fetchSticker   func(ctx context.Context, sticker *waE2E.StickerMessage) ([]byte, error)
	placeMu        sync.Mutex // one pin or archive at a time, so the limit holds
}

// webhookPayload is what the webhook, its template and the WebSocket get. docs/webhooks.md says
// which fields each event has.
type webhookPayload struct {
	Event        string    `json:"event"`
	MessageID    string    `json:"message_id,omitempty"`  // of the message that an edit, reaction or vote is about
	MessageIDs   []string  `json:"message_ids,omitempty"` // receipts
	DeviceID     string    `json:"device_id"`
	From         string    `json:"from,omitempty"`
	Chat         string    `json:"chat,omitempty"`   // full JID of the chat; the group for group messages
	Sender       string    `json:"sender,omitempty"` // full JID of the sender
	PushName     string    `json:"push_name,omitempty"`
	FromMe       bool      `json:"from_me,omitempty"`
	Message      string    `json:"message,omitempty"`
	MediaType    string    `json:"media_type,omitempty"` // image, audio, video, document, sticker, location, contact, poll
	MediaMime    string    `json:"media_mime,omitempty"`
	Caption      string    `json:"caption,omitempty"`
	QuotedID     string    `json:"quoted_id,omitempty"`
	IsGroup      bool      `json:"is_group,omitempty"`
	Available    *bool     `json:"available,omitempty"` // presence events only
	Reaction     *string   `json:"reaction,omitempty"`  // empty = taken back
	Options      *[]string `json:"options,omitempty"`   // poll votes; empty = taken back
	Status       string    `json:"status,omitempty"`    // receipts, calls and connection
	Action       string    `json:"action,omitempty"`    // what changed in a group
	Value        string    `json:"value,omitempty"`     // the new value of it
	Participants []string  `json:"participants,omitempty"`
	CallID       string    `json:"call_id,omitempty"`
	Video        bool      `json:"video,omitempty"`
	Reason       string    `json:"reason,omitempty"`
	Time         time.Time `json:"time"`
}

// webhookURL is where events of this device go, or "" for nowhere.
func (d *device) webhookURL() string {
	if own := d.ownWebhookURL(); own != "" {
		return own
	}
	return d.integrations().Webhook.URL
}

func (d *device) ownWebhookURL() string {
	if own := d.ownWebhook.Load(); own != nil {
		return *own
	}
	return ""
}

func (d *device) handleEvent(evt interface{}) {
	d.handling.Add(1)
	defer d.handling.Add(-1)
	defer logPanic(evt)
	switch v := evt.(type) {
	case *events.Message:
		if d.repeated(v) {
			return
		}
		if v.Info.IsFromMe { // sent from the phone or another linked device
			d.record(context.Background(), v)
			d.toChatwoot(v, true)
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
		d.toChatwoot(v, true)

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
		if !payload.describeInto(v.Message) {
			return
		}
		metricMessagesReceived.WithLabelValues(d.id).Inc()
		d.emit(payload)

		// n8n and the AI only get what someone wrote, not the menus of other bots.
		if v.Message.GetConversation() == "" && v.Message.GetExtendedTextMessage() == nil {
			return
		}
		if payload.Message != "" {
			d.integrations().forward(payload)
		}

		if d.aiReply != nil && payload.Message != "" && time.Since(v.Info.Timestamp) < aiMaxAge {
			chat := sender
			if v.Info.IsGroup {
				chat = v.Info.Chat.ToNonAD()
			}
			d.aiReply(d, chat, sender, v.Info.ID, payload.Message)
		}

	case *events.PairSuccess:
		d.limitStatuses()

	default:
		if receipt, ok := evt.(*events.Receipt); ok {
			d.receiptToChatwoot(receipt)
			d.receiptToBroadcast(receipt)
		}
		d.handleOtherEvent(evt)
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

// webhookClient gives up on servers that never answer, so their requests don't pile up.
var webhookClient = &http.Client{Timeout: 30 * time.Second}

var webhookRetryDelays = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

func (d *device) postWebhook(payload webhookPayload, defaultBody []byte) {
	in := d.integrations()
	if !slices.Contains(in.Webhook.chosenEvents(), payload.Event) {
		return
	}
	body := defaultBody
	if in.template != nil {
		var buf bytes.Buffer
		if err := in.template.Execute(&buf, payload); err == nil {
			body = buf.Bytes()
		} else {
			slog.Warn("webhook template render failed, using default JSON", "err", err)
		}
	}
	url := d.webhookURL() // the retries go to the same place, even if it changes meanwhile
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			slog.Error("webhook request build failed", "err", err)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		if in.Webhook.Secret != "" {
			mac := hmac.New(sha256.New, []byte(in.Webhook.Secret))
			mac.Write(body)
			req.Header.Set("X-Relix-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		}
		resp, err := webhookClient.Do(req)
		if err == nil {
			code := resp.StatusCode
			resp.Body.Close()
			if code < 500 {
				metricWebhookDeliveries.WithLabelValues(d.id, "success").Inc()
				if code >= 400 { // it arrived, but the address or a login is probably wrong
					d.webhooks.note(url, fmt.Errorf("the server answered %s", resp.Status))
				} else {
					d.webhooks.note(url, nil)
				}
				return
			}
			err = fmt.Errorf("the server answered %s", resp.Status)
			slog.Warn("webhook server error", "attempt", attempt+1, "status", code)
		} else {
			slog.Warn("webhook request failed", "attempt", attempt+1, "err", err)
		}

		if attempt >= len(webhookRetryDelays) {
			slog.Error("webhook gave up after retries", "url", url)
			metricWebhookDeliveries.WithLabelValues(d.id, "failed").Inc()
			d.webhooks.note(url, err)
			return
		}
		time.Sleep(webhookRetryDelays[attempt])
	}
}
