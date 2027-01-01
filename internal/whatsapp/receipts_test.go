package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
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
	d.wac.Store.LIDs = m.container.LIDMap // what linking sets up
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
	receipt(group, types.ReceiptTypeRead, false, "T4") // the members couldn't be read
	status(group, "T4", "sent")

	// In a group it takes everyone.
	hidden, other := types.NewJID("190000000000077", types.HiddenUserServer), types.NewJID("628555003", types.DefaultUserServer)
	if err := d.wac.Store.LIDs.PutLIDMapping(ctx, hidden, other); err != nil {
		t.Fatal(err)
	}
	d.groupMembers = func(context.Context, types.JID) ([]types.JID, error) { return []types.JID{own, person, hidden}, nil }
	from := func(sender types.JID, kind types.ReceiptType, id string) {
		sender.Device = 3
		d.handleEvent(&events.Receipt{MessageSource: types.MessageSource{Chat: group, Sender: sender, IsGroup: true}, MessageIDs: []string{id}, Type: kind})
	}
	from(person, types.ReceiptTypeDelivered, "G1") // faster than the message is stored
	d.handleEvent(incoming("G1", group, own, now, textMessage("to everyone")))
	from(person, types.ReceiptTypeRead, "G1")
	from(person, types.ReceiptTypeDelivered, "G1")
	from(types.NewJID("628555009", types.DefaultUserServer), types.ReceiptTypeRead, "G1") // joined later
	status(group, "G1", "sent")
	from(other, types.ReceiptTypeDelivered, "G1") // listed by hidden ID
	status(group, "G1", "delivered")
	m.cleanHistory(ctx) // keeps what is still needed
	from(hidden, types.ReceiptTypePlayed, "G1")
	status(group, "G1", "read")
	m.cleanHistory(ctx) // and who read it, and when

	// The times come from WhatsApp, and the first of each kind counts.
	at := func(minutes int) time.Time { return now.Add(time.Duration(minutes) * time.Minute).Truncate(time.Second) }
	timed := func(chat, sender types.JID, kind types.ReceiptType, id string, minutes int) {
		d.handleEvent(&events.Receipt{MessageSource: types.MessageSource{Chat: chat, Sender: sender, IsGroup: chat == group}, MessageIDs: []string{id}, Type: kind, Timestamp: at(minutes)})
	}
	info := func(id, status string, want ...string) {
		t.Helper()
		got, err := m.MessageInfo(ctx, ownNumber, id)
		if err != nil || got.Status != status || !got.Time.Equal(now.Truncate(time.Second)) {
			t.Errorf("info of %s = %+v, %v", id, got, err)
		}
		people := []string{}
		for _, r := range got.Receipts {
			line := parseJID(r.JID).User + " " + r.Status
			for _, when := range []*time.Time{r.DeliveredAt, r.ReadAt} {
				if when == nil {
					line += " -"
				} else {
					line += fmt.Sprintf(" %d", int(when.Sub(at(0)).Minutes()))
				}
			}
			people = append(people, line)
		}
		if !slices.Equal(people, want) {
			t.Errorf("info of %s = %q, want %q", id, people, want)
		}
	}
	timed(person, person, types.ReceiptTypeDelivered, "I1", 1) // faster than the message is stored
	d.handleEvent(incoming("I1", person, own, now, textMessage("one")))
	info("I1", "delivered", "628555002 delivered 1 -")
	timed(person, person, types.ReceiptTypeRead, "I1", 2)
	timed(person, person, types.ReceiptTypePlayed, "I1", 3)
	timed(person, person, types.ReceiptTypeDelivered, "I1", 4) // from another device
	info("I1", "read", "628555002 read 1 2")
	d.handleEvent(incoming("I2", group, own, now, textMessage("to everyone")))
	info("I2", "sent", "628555002 sent - -", "628555003 sent - -")
	timed(group, other, types.ReceiptTypeRead, "I2", 5)
	timed(group, other, types.ReceiptTypeDelivered, "I2", 6) // later than it was read, but sent before
	info("I2", "sent", "628555003 read 6 5", "628555002 sent - -")
	timed(group, person, types.ReceiptTypeDelivered, "I2", 7)
	info("I2", "delivered", "628555003 read 6 5", "628555002 delivered 7 -")
	for _, id := range []string{"T3", "nothing"} {
		if _, err := m.MessageInfo(ctx, ownNumber, id); !errors.Is(err, ErrNotSent) {
			t.Errorf("info of %s: %v", id, err)
		}
	}
	m.deleteMessages(ctx, ownNumber, `id IN ('I1', 'I2')`)
	m.cleanHistory(ctx)
	var left int
	if err := m.history.db.QueryRow(`SELECT COUNT(*) FROM relix_group_receipts WHERE id IN ('I1', 'I2')`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d receipts left, %v", left, err)
	}

	d.handleEvent(incoming("T6", own, own, now, textMessage("note to self")))
	status(own, "T6", "read")
	info("T6", "read")
	m.deleteMessages(ctx, ownNumber, `id = ?`, "T6")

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
	for _, column := range []string{"delivered_at", "read_at"} { // new in v1.6.8
		if _, err := m.db.Exec(`ALTER TABLE relix_group_receipts DROP COLUMN ` + column); err != nil {
			t.Fatal(err)
		}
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
