package whatsapp

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func testReceipts(t *testing.T, m *Manager) {
	ctx := t.Context()
	d := linkedDevice(m)
	defer delete(m.linked, ownNumber)
	person := types.NewJID("628555002", types.DefaultUserServer)
	group := types.NewJID("120363000000000088", types.GroupServer)
	defer m.deleteMessages(ctx, ownNumber, `chat IN (?, ?)`, person.String(), group.String())
	now := time.Now()
	status := func(chat types.JID, id, want string) {
		t.Helper()
		messages, _, err := m.ChatMessages(ctx, ownNumber, chat.String(), "", 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, msg := range messages {
			if msg.ID == id {
				if msg.Status != want {
					t.Errorf("%s = %q, want %q", id, msg.Status, want)
				}
				return
			}
		}
		t.Errorf("%s isn't stored", id)
	}
	receipt := func(chat types.JID, kind types.ReceiptType, fromMe bool, ids ...string) {
		d.handleEvent(&events.Receipt{MessageSource: types.MessageSource{Chat: chat, Sender: person, IsFromMe: fromMe, IsGroup: chat == group}, MessageIDs: ids, Type: kind})
	}

	d.handleEvent(incoming("T1", person, own, now, textMessage("one")))
	d.handleEvent(incoming("T2", person, own, now, textMessage("two")))
	d.handleEvent(incoming("T3", person, person, now, textMessage("theirs")))
	d.handleEvent(incoming("T4", group, own, now, textMessage("to a group")))
	status(person, "T1", "sent")
	status(person, "T3", "")
	receipt(person, types.ReceiptTypeSender, true, "T1")
	receipt(person, types.ReceiptTypeRetry, false, "T1")
	status(person, "T1", "sent")
	receipt(person, types.ReceiptTypeDelivered, false, "T1", "T2", "T3")
	status(person, "T1", "delivered")
	status(person, "T3", "")
	receipt(person, types.ReceiptTypeRead, false, "T1")
	receipt(person, types.ReceiptTypeDelivered, false, "T1") // late, from another device
	status(person, "T1", "read")
	status(person, "T2", "delivered")
	receipt(group, types.ReceiptTypeRead, false, "T4")
	status(group, "T4", "sent")

	// Faster than the message is stored.
	receipt(person, types.ReceiptTypeRead, false, "T5")
	receipt(person, types.ReceiptTypeDelivered, false, "T5")
	d.handleEvent(incoming("T5", person, own, now, textMessage("five")))
	status(person, "T5", "read")

	// From the phone, after linking.
	web := func(id string, fromMe bool, on waWeb.WebMessageInfo_Status) *waHistorySync.HistorySyncMsg {
		return &waHistorySync.HistorySyncMsg{Message: &waWeb.WebMessageInfo{
			Key:     &waCommon.MessageKey{ID: proto.String(id), FromMe: proto.Bool(fromMe), RemoteJID: proto.String(person.String())},
			Message: textMessage(id), MessageTimestamp: proto.Uint64(uint64(now.Unix())), Status: on.Enum(),
		}}
	}
	d.handleEvent(&events.HistorySync{Data: &waHistorySync.HistorySync{
		SyncType: waHistorySync.HistorySync_RECENT.Enum(),
		Conversations: []*waHistorySync.Conversation{{ID: proto.String(person.String()), Messages: []*waHistorySync.HistorySyncMsg{
			web("P1", true, waWeb.WebMessageInfo_DELIVERY_ACK), web("P2", true, waWeb.WebMessageInfo_PLAYED),
			web("P3", true, waWeb.WebMessageInfo_PENDING), web("P4", false, waWeb.WebMessageInfo_READ),
		}}},
	}})
	for id, want := range map[string]string{"P1": "delivered", "P2": "read", "P3": "", "P4": ""} {
		status(person, id, want)
	}
}

// Messages saved by an older version stay readable, without a status.
func TestReceiptColumnIsAdded(t *testing.T) {
	cfg := config.Config{Database: config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}}
	m, err := NewManager(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	linkedDevice(m).handleEvent(incoming("OLD", budi, own, time.Now(), textMessage("old")))
	if _, err := m.db.Exec(`ALTER TABLE relix_messages DROP COLUMN receipt`); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time the column is there
		if m, err = NewManager(t.Context(), cfg); err != nil {
			t.Fatal(err)
		}
	}
	got, _, err := m.ChatMessages(t.Context(), ownNumber, budi.String(), "", 10)
	if err != nil || len(got) != 1 || got[0].Text != "old" || got[0].Status != "" {
		t.Errorf("old messages = %+v, %v", got, err)
	}
}
