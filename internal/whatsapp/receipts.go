package whatsapp

import (
	"context"
	"log/slog"
	"time"

	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// How far a message from this number got. Stored as a number, so it only goes up.
const (
	receiptSent = iota + 1 // WhatsApp has it
	receiptDelivered
	receiptRead
)

var receiptStatus = [...]string{"", "sent", "delivered", "read"}

// statusOf returns what the API calls a receipt. In the chat with oneself nobody else can receive or
// read a message, so what was sent counts as read, as on the phone.
func statusOf(deviceID, chat string, receipt int) string {
	if receipt > 0 && chat == types.NewJID(deviceID, types.DefaultUserServer).String() {
		receipt = receiptRead
	}
	return receiptStatus[receipt]
}

// earlyReceipts is how long a receipt waits for its message, which can be stored a little later.
const earlyReceipts = time.Minute

type earlyReceipt struct {
	level int
	at    time.Time
}

// firstReceipt is what is known about a message when it is stored. For a group that is only that it
// was sent, see followGroupMessage; the own status has no receipts here.
func firstReceipt(chat string, fromMe bool, onPhone waWeb.WebMessageInfo_Status) int {
	if !fromMe || chat == types.StatusBroadcastJID.String() {
		return 0
	}
	switch {
	case onPhone < waWeb.WebMessageInfo_SERVER_ACK:
		return 0
	case onPhone == waWeb.WebMessageInfo_SERVER_ACK, parseJID(chat).Server == types.GroupServer:
		return receiptSent
	case onPhone == waWeb.WebMessageInfo_DELIVERY_ACK:
		return receiptDelivered
	}
	return receiptRead
}

// receiptToInbox follows messages from this number.
func (d *device) receiptToInbox(ctx context.Context, v *events.Receipt) {
	level := 0
	switch v.Type {
	case types.ReceiptTypeDelivered:
		level = receiptDelivered
	case types.ReceiptTypeRead, types.ReceiptTypePlayed:
		level = receiptRead
	}
	if level == 0 || v.IsFromMe || v.Chat.Server == types.BroadcastServer {
		return
	}
	if v.Chat.Server == types.GroupServer {
		d.groupReceiptToInbox(ctx, v, level)
		return
	}
	person := d.phoneJID(v.Chat, v.SenderAlt).String()
	for _, id := range v.MessageIDs {
		if err := d.mgr.storePrivateReceipt(ctx, d.number(), id, person, level, v.Timestamp); err != nil {
			slog.Warn("storing when a message arrived failed", "device", d.number(), "id", id, "err", err)
		}
	}
	now := time.Now()
	d.receiptMu.Lock()
	for id, early := range d.receipts {
		if now.Sub(early.at) > earlyReceipts {
			delete(d.receipts, id)
		}
	}
	if d.receipts == nil {
		d.receipts = map[string]earlyReceipt{}
	}
	for _, id := range v.MessageIDs {
		d.receipts[id] = earlyReceipt{max(level, d.receipts[id].level), now}
	}
	d.receiptMu.Unlock()
	for _, id := range v.MessageIDs {
		d.storeReceipt(ctx, id, level)
	}
}

// applyEarlyReceipt is for a message that was just stored.
func (d *device) applyEarlyReceipt(ctx context.Context, id string) {
	d.receiptMu.Lock()
	early := d.receipts[id]
	d.receiptMu.Unlock()
	if early.level > 0 {
		d.storeReceipt(ctx, id, early.level)
	}
}

func (d *device) storeReceipt(ctx context.Context, id string, level int) {
	err := d.mgr.updateMessage(ctx, d.number(), id, `receipt = ?`, []any{level},
		`receipt < ? AND from_me = 1 AND chat <> 'status@broadcast'`, level)
	if err != nil {
		slog.Warn("storing a receipt failed", "device", d.number(), "id", id, "err", err)
	}
}
