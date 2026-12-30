package whatsapp

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

const ownNumber = "628111"

var (
	own   = types.NewJID(ownNumber, types.DefaultUserServer)
	budi  = types.NewJID("628222", types.DefaultUserServer)
	sari  = types.NewJID("628333", types.DefaultUserServer)
	group = types.NewJID("1203", types.GroupServer)
)

func linkedDevice(m *Manager) *device {
	ds := m.container.NewDevice()
	jid := own
	jid.Device = 5
	ds.ID = &jid
	d := m.newDevice(ds, ownNumber, "", "")
	d.aiReply = nil
	m.linked[ownNumber] = d
	return d
}

func textMessage(text string) *waE2E.Message { return &waE2E.Message{Conversation: proto.String(text)} }

func incoming(id string, chat, sender types.JID, at time.Time, msg *waE2E.Message) *events.Message {
	return (&events.Message{RawMessage: msg, Info: types.MessageInfo{
		MessageSource: types.MessageSource{Chat: chat, Sender: sender, IsFromMe: sender.User == ownNumber, IsGroup: chat.Server != types.DefaultUserServer},
		ID:            id, Timestamp: at, PushName: "Name of " + sender.User,
	}}).UnwrapRaw()
}

func protocol(kind waE2E.ProtocolMessage_Type, id string, edited *waE2E.Message) *waE2E.Message {
	return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: kind.Enum(), Key: &waCommon.MessageKey{ID: proto.String(id)}, EditedMessage: edited}}
}

func ids(messages []Message) []string {
	out := []string{}
	for _, m := range messages {
		out = append(out, m.ID)
	}
	return out
}

// testHistory is part of TestStorage, so it runs on both databases.
func testHistory(t *testing.T, m *Manager) {
	ctx := t.Context()
	d := linkedDevice(m)
	defer delete(m.linked, ownNumber)
	now := time.Now().Truncate(time.Second)
	page := func(chat types.JID, before string, limit int) ([]Message, bool) {
		t.Helper()
		messages, more, err := m.ChatMessages(ctx, ownNumber, chat.String(), before, limit)
		if err != nil {
			t.Fatal(err)
		}
		return messages, more
	}
	get := func(chat types.JID, id string) Message {
		t.Helper()
		messages, _ := page(chat, "", 100)
		for _, msg := range messages {
			if msg.ID == id {
				return msg
			}
		}
		t.Fatalf("message %s is not in %s: %v", id, chat, ids(messages))
		return Message{}
	}
	unread := func(chat types.JID) int {
		t.Helper()
		chats, err := m.Chats(ctx, ownNumber)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range chats {
			if c.Chat == chat.String() {
				return c.Unread
			}
		}
		return -1
	}

	// Several messages in the same second keep the order they arrived in.
	for i := range 5 {
		d.handleEvent(incoming(fmt.Sprint("A", i), budi, budi, now, textMessage(fmt.Sprint("hi\x00 ", i))))
	}
	d.handleEvent(incoming("A4", budi, budi, now, textMessage("delivered twice")))
	d.handleEvent(incoming("S1", types.StatusBroadcastJID, budi, now, textMessage("a status update")))
	status := textMessage("")
	status.Conversation, status.ExtendedTextMessage = nil, &waE2E.ExtendedTextMessage{Text: proto.String("my status"), BackgroundArgb: proto.Uint32(0xFF0E7490)}
	d.handleEvent(incoming("S2", types.StatusBroadcastJID, own, now, status))
	d.handleEvent(incoming("S3", types.StatusBroadcastJID, own, now.Add(-25*time.Hour), textMessage("yesterday's status")))
	d.handleEvent(incoming("S4", types.StatusBroadcastJID, own, now.Add(-time.Hour), textMessage("earlier status")))
	statuses, err := m.Statuses(ctx, ownNumber)
	if err != nil || len(statuses) != 2 || statuses[0].ID != "S2" || statuses[0].Text != "my status" || statuses[0].Background != 0xFF0E7490 ||
		!statuses[0].ExpiresAt.Equal(now.Add(24*time.Hour)) || statuses[1].ID != "S4" {
		t.Errorf("statuses = %+v, %v", statuses, err)
	}
	d.handleEvent(incoming("S5", types.StatusBroadcastJID, budi, now, protocol(waE2E.ProtocolMessage_REVOKE, "S2", nil)))
	d.handleEvent(incoming("S6", types.StatusBroadcastJID, own, now, protocol(waE2E.ProtocolMessage_REVOKE, "S4", nil)))
	if statuses, _ := m.Statuses(ctx, ownNumber); len(statuses) != 1 || statuses[0].ID != "S2" {
		t.Errorf("statuses after deleting one = %+v", statuses)
	}
	for _, id := range []string{"S1", "missing", "S4"} {
		if err := m.DeleteStatus(ctx, ownNumber, id); err != ErrStatusNotFound {
			t.Errorf("deleting %s = %v", id, err)
		}
	}
	d.handleEvent(incoming("L1", types.NewJID("99", types.BroadcastServer), sari, now, textMessage("to a list")))
	if got, more := page(budi, "", 2); !slices.Equal(ids(got), []string{"A3", "A4"}) || !more || got[1].Text != "hi 4" || !got[0].Time.Equal(now) {
		t.Errorf("latest page = %+v, more %v", got, more)
	}
	if got, more := page(budi, "A3", 100); !slices.Equal(ids(got), []string{"A0", "A1", "A2"}) || more {
		t.Errorf("older page = %v, more %v", ids(got), more)
	}
	if got := get(sari, "L1"); got.Text != "to a list" || got.SenderName != "Name of 628333" {
		t.Errorf("broadcast list message = %+v", got)
	}
	if chats, err := m.Chats(ctx, ownNumber); err != nil || len(chats) != 2 {
		t.Errorf("chats = %+v, %v; want two without the status update", chats, err)
	}
	d.handleEvent(incoming("O0", sari, own, now.Add(time.Second), textMessage("an answer")))
	if chats, _ := m.Chats(ctx, ownNumber); len(chats) != 2 || chats[0].Name != "Name of 628333" || chats[0].LastMessage.ID != "O0" {
		t.Errorf("chats after an answer = %+v", chats)
	}
	if got := unread(budi); got != 5 {
		t.Errorf("unread = %d, want 5", got)
	}
	d.handleEvent(&events.Receipt{MessageSource: types.MessageSource{Chat: budi, Sender: own, IsFromMe: true}, Type: types.ReceiptTypeRead})
	if got := unread(budi); got != 0 {
		t.Errorf("unread after reading on the phone = %d", got)
	}

	for since, want := range map[time.Time][2]int{now: {1, 6}, now.Add(time.Second): {1, 0}, now.Add(time.Minute): {0, 0}} {
		if got, err := m.CountMessages(ctx, since); err != nil || got.Sent != want[0] || got.Received != want[1] || !got.Saved {
			t.Errorf("count since %v = %+v, %v; want %v", since, got, err, want)
		}
	}

	// Reactions: one for each person.
	for _, r := range []struct {
		from  types.JID
		emoji string
	}{{sari, "x"}, {budi, "a"}, {sari, "b"}, {budi, ""}} {
		d.handleEvent(incoming("R", budi, r.from, now, &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{
			Key: &waCommon.MessageKey{ID: proto.String("A1")}, Text: proto.String(r.emoji)}}))
	}
	if got := get(budi, "A1").Reactions; len(got) != 1 || got[0] != (Reaction{sari.String(), "b"}) {
		t.Errorf("reactions = %v", got)
	}

	// Only the author can edit or delete, except for admins.
	d.handleEvent(incoming("G1", group, budi, now, textMessage("original")))
	edit := protocol(waE2E.ProtocolMessage_MESSAGE_EDIT, "G1", textMessage("changed"))
	d.handleEvent(incoming("E1", group, sari, now, edit))
	if got := get(group, "G1"); got.Text != "original" || got.Edited {
		t.Errorf("edited by someone else: %+v", got)
	}
	d.handleEvent(incoming("E2", group, budi, now, edit))
	if got := get(group, "G1"); got.Text != "changed" || !got.Edited || d.lookup("G1") == nil {
		t.Errorf("after an edit = %+v", got)
	}
	revoke := protocol(waE2E.ProtocolMessage_REVOKE, "G1", nil)
	d.handleEvent(incoming("E3", group, sari, now, revoke))
	if get(group, "G1").Revoked {
		t.Error("deleted by someone who isn't an admin")
	}
	byAdmin := incoming("E4", group, sari, now, revoke)
	byAdmin.Info.Edit = types.EditAttributeAdminRevoke
	d.handleEvent(byAdmin)
	if got := get(group, "G1"); !got.Revoked || got.Text != "" || d.lookup("G1") != nil {
		t.Errorf("after deletion = %+v", got)
	}

	// Own messages keep what is needed to forward them, also without the cache.
	image := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("a photo"), Mimetype: proto.String("image/jpeg"), MediaKey: []byte{1, 2},
		ContextInfo: &waE2E.ContextInfo{QuotedMessage: textMessage("hi 0")}}}
	d.handleEvent(incoming("O1", budi, own, now, image))
	if got := get(budi, "O1"); !got.FromMe || got.Type != "image" || got.MediaMime != "image/jpeg" || got.Quoted != "hi 0" || got.SenderName != "" {
		t.Errorf("own image = %+v", got)
	}
	d.msgCache = map[string]*events.Message{}
	if evt := d.lookup("O1"); evt == nil || !proto.Equal(evt.Message, image) || !evt.Info.IsFromMe || evt.Info.Chat != budi {
		t.Errorf("restored message = %+v", evt)
	}
	d.handleEvent(incoming("V1", budi, budi, now, &waE2E.Message{ViewOnceMessage: &waE2E.FutureProofMessage{Message: image}}))
	d.msgCache = map[string]*events.Message{}
	if got := get(budi, "V1"); got.Text != "" || proto.Size(d.lookup("V1").Message) != 0 {
		t.Errorf("a view-once photo was kept: %+v", got)
	}

	// Disappearing messages disappear.
	vanishing := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("gone soon"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(60)}}}
	d.handleEvent(incoming("D1", sari, sari, now.Add(-2*time.Minute), vanishing))
	if got, _ := page(sari, "", 10); slices.Contains(ids(got), "D1") {
		t.Error("an expired message is still shown")
	}

	d.handleEvent(&events.DeleteForMe{ChatJID: budi, MessageID: "A0"})
	if got, _ := page(budi, "", 100); slices.Contains(ids(got), "A0") {
		t.Error("a message deleted on the phone is still there")
	}
	d.handleEvent(&events.DeleteChat{JID: sari, Timestamp: now.Add(-time.Hour), FromFullSync: true})
	if unread(sari) == -1 {
		t.Error("an old deletion removed newer messages")
	}
	d.handleEvent(&events.DeleteChat{JID: sari, Timestamp: now.Add(time.Second)})
	if unread(sari) != -1 {
		t.Error("a chat deleted on the phone is still there")
	}

	// What the phone sends after linking: newest first, partly known, partly too old.
	web := func(id string, fromMe bool, at time.Time) *waHistorySync.HistorySyncMsg {
		return &waHistorySync.HistorySyncMsg{Message: &waWeb.WebMessageInfo{
			Key:     &waCommon.MessageKey{ID: proto.String(id), FromMe: proto.Bool(fromMe), RemoteJID: proto.String(budi.String())},
			Message: textMessage("old " + id), MessageTimestamp: proto.Uint64(uint64(at.Unix())),
		}}
	}
	second := web("H2", true, now.Add(-time.Hour))
	second.Message.Starred = proto.Bool(true)
	second.Message.Reactions = []*waWeb.Reaction{{Key: &waCommon.MessageKey{FromMe: proto.Bool(false)}, Text: proto.String("y")}}
	d.handleEvent(&events.HistorySync{Data: &waHistorySync.HistorySync{
		SyncType: waHistorySync.HistorySync_RECENT.Enum(),
		Conversations: []*waHistorySync.Conversation{{ID: proto.String(budi.String()), Messages: []*waHistorySync.HistorySyncMsg{
			web("A1", false, now), second, web("H1", false, now.Add(-time.Hour)), web("H0", false, now.AddDate(0, 0, -31)),
		}}, {ID: proto.String("status@broadcast")}},
	}})
	got, _ := page(budi, "", 100)
	if !slices.Equal(ids(got), []string{"H1", "H2", "A1", "A2", "A3", "A4", "O1", "V1"}) {
		t.Errorf("after importing = %v", ids(got))
	}
	if h := get(budi, "H2"); !h.FromMe || !h.Starred || len(h.Reactions) != 1 || h.Reactions[0].Sender != budi.String() {
		t.Errorf("imported message = %+v", h)
	}
	if n := unread(budi); n != 1 { // V1
		t.Errorf("unread after importing = %d", n)
	}
	if err := m.RequestHistory(ctx, ownNumber, "628999"); err != ErrNoOldestMessage {
		t.Errorf("asking for a chat without messages = %v", err)
	}

	// Custom names and labels
	paid, err := m.SaveLabel(ctx, Label{Name: "Paid", Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	custom := "Budi the reseller"
	if _, err := m.UpdateChat(ctx, ownNumber, budi.User, &custom, []string{paid.ID}); err != nil {
		t.Fatal(err)
	}
	find := func() Chat {
		t.Helper()
		chats, err := m.Chats(ctx, ownNumber)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range chats {
			if c.Chat == budi.String() {
				return c
			}
		}
		t.Fatal("the chat is gone")
		return Chat{}
	}
	if c := find(); c.Name != custom || c.ChatInfo.Name != custom || !slices.Equal(c.Labels, []Label{paid}) {
		t.Errorf("named chat = %+v", c)
	}
	var stored string
	if err := m.db.QueryRow(`SELECT name FROM relix_chat_info`).Scan(&stored); err != nil || stored == "" || stored == custom {
		t.Errorf("stored name = %q, %v; want it encrypted", stored, err)
	}
	custom = ""
	if info, err := m.UpdateChat(ctx, ownNumber, budi.User, &custom, nil); err != nil || len(info.Labels) != 1 {
		t.Errorf("clearing the name = %+v, %v", info, err)
	}
	if _, err := m.UpdateChat(ctx, ownNumber, budi.User, nil, []string{"unknown"}); err != ErrLabelNotFound {
		t.Errorf("an unknown label = %v", err)
	}
	if err := m.DeleteLabel(ctx, paid.ID); err != nil {
		t.Fatal(err)
	}
	if c := find(); c.Name != "Name of 628222" || len(c.Labels) != 0 {
		t.Errorf("chat without a name and label = %+v", c)
	}

	// Settings
	if _, err := m.UpdateHistorySettings(ctx, func(s *HistorySettings) { s.Days = -1 }); err != ErrInvalidHistorySettings {
		t.Errorf("negative days = %v", err)
	}
	for _, message := range []struct {
		id  string
		age int
	}{{"T20", 20}, {"T5", 5}} {
		d.handleEvent(incoming(message.id, sari, sari, now.AddDate(0, 0, -message.age), textMessage("aged")))
	}
	if _, err := m.UpdateHistorySettings(ctx, func(s *HistorySettings) { s.Days = 7 }); err != nil {
		t.Fatal(err)
	}
	if got, _ := page(sari, "", 10); !slices.Equal(ids(got), []string{"T5"}) {
		t.Errorf("with 7 days = %v", ids(got))
	}
	count := func() (n int) {
		if err := m.db.QueryRow(`SELECT COUNT(*) FROM relix_messages`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := m.UpdateHistorySettings(ctx, func(s *HistorySettings) { s.Save = false }); err != nil {
		t.Fatal(err)
	}
	d.handleEvent(incoming("M1", budi, budi, now, textMessage("in memory")))
	if got, _ := page(budi, "", 10); !slices.Equal(ids(got), []string{"M1"}) || count() != 0 {
		t.Errorf("with saving off = %v, %d in the database", ids(got), count())
	}
	if _, err := m.UpdateHistorySettings(ctx, func(s *HistorySettings) { s.Days = 90 }); err != nil {
		t.Fatal(err)
	}
	if got, _ := page(budi, "", 10); len(got) != 1 {
		t.Error("changing the days while saving is off lost the messages in memory")
	}
	if _, err := m.UpdateHistorySettings(ctx, func(s *HistorySettings) { s.Save = true }); err != nil {
		t.Fatal(err)
	}
	d.handleEvent(incoming("K1", budi, budi, now, textMessage("kept")))
	d.handleEvent(incoming("K2", budi, own, now, textMessage("kept too")))
}

func TestPinContent(t *testing.T) {
	for _, pinned := range []bool{true, false} {
		msg := pinContent(&waCommon.MessageKey{ID: proto.String("A1")}, pinned, 86400)
		kind, seconds := msg.GetPinInChatMessage().GetType(), msg.GetMessageContextInfo().MessageAddOnDurationInSecs
		wantKind, want := waE2E.PinInChatMessage_PIN_FOR_ALL, uint32(86400)
		if !pinned {
			wantKind, want = waE2E.PinInChatMessage_UNPIN_FOR_ALL, 0
		}
		if kind != wantKind || seconds == nil || *seconds != want {
			t.Errorf("pinned %v: %v for %v seconds", pinned, kind, seconds)
		}
	}
}

// The phone may keep a chat under the hidden ID only, and then sends nothing for the number.
func TestHistoryAddresses(t *testing.T) {
	ctx := t.Context()
	m := newAIManager(t, filepath.Join(t.TempDir(), "relix.db"), config.AIConfig{})
	d := linkedDevice(m)
	d.wac.Store.LIDs = m.container.LIDMap // what linking sets up
	lid := types.NewJID("777", types.HiddenUserServer)
	if err := d.wac.Store.LIDs.PutLIDMapping(ctx, lid, budi); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	d.handleEvent(incoming("O1", budi, own, now, textMessage("sent by Relix")))
	oldest := m.originalMessage(ownNumber, "O1").Info

	var asked []string
	d.askPhone = func(_ context.Context, info *types.MessageInfo) (string, error) {
		asked = append(asked, info.Chat.Server+" "+info.ID)
		return fmt.Sprint("R", len(asked)), nil
	}
	answer := func(request string, conversations ...*waHistorySync.Conversation) {
		d.handleEvent(&events.HistorySync{
			Notification: &waE2E.HistorySyncNotification{PeerDataRequestSessionID: proto.String(request)},
			Data:         &waHistorySync.HistorySync{SyncType: waHistorySync.HistorySync_ON_DEMAND.Enum(), Conversations: conversations},
		})
	}
	ask := func() {
		t.Helper()
		asked = nil
		if err := d.askHistory(ctx, budi.String(), d.historyAddresses(ctx, oldest)); err != nil {
			t.Fatal(err)
		}
	}

	ask()
	answer("R1")
	if !slices.Equal(asked, []string{"lid O1", "s.whatsapp.net O1"}) || len(d.asked) != 1 {
		t.Errorf("after an empty answer: asked %v, waiting for %v", asked, d.asked)
	}
	answer("R2")
	if len(asked) != 2 || len(d.asked) != 0 {
		t.Errorf("after two empty answers: asked %v, waiting for %v", asked, d.asked)
	}

	ask()
	answer("", &waHistorySync.Conversation{ID: proto.String(lid.String()), Messages: []*waHistorySync.HistorySyncMsg{{Message: &waWeb.WebMessageInfo{
		Key:     &waCommon.MessageKey{ID: proto.String("H1"), FromMe: proto.Bool(false), RemoteJID: proto.String(lid.String())},
		Message: textMessage("older"), MessageTimestamp: proto.Uint64(uint64(now.Add(-time.Hour).Unix())),
	}}}})
	list, _, err := m.ChatMessages(ctx, ownNumber, budi.String(), "", 10)
	if err != nil || !slices.Equal(ids(list), []string{"H1", "O1"}) || len(asked) != 1 || len(d.asked) != 0 {
		t.Errorf("messages = %v, %v; asked %v, waiting for %v", ids(list), err, asked, d.asked)
	}
}

func TestHistoryRestart(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "relix.db")
	m := newAIManager(t, dsn, config.AIConfig{})
	d := linkedDevice(m)
	start := time.Now().Add(-10 * time.Minute)
	for i, msg := range []struct {
		from types.JID
		text string
	}{{budi, "long ago"}, {own, "hello from a person"}, {budi, "one"}, {budi, "two"}, {own, "answer"}, {budi, "three"}, {budi, "newer"}} {
		at := start.Add(time.Duration(i) * time.Second)
		if i < 2 {
			at = at.Add(-2 * time.Hour)
		}
		d.handleEvent(incoming(fmt.Sprint("M", i), budi, msg.from, at, textMessage(msg.text)))
	}
	m.db.Close()

	m = newAIManager(t, dsn, config.AIConfig{})
	turns, err := m.recentTurns(context.Background(), ownNumber, budi.String(), "M5", 20, time.Hour)
	want := "[{user one\ntwo} {assistant answer} {user three}]"
	if err != nil || fmt.Sprint(turns) != want {
		t.Errorf("the AI continues from %v, %v; want %s", turns, err, want)
	}
}
