package whatsapp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestEvents(t *testing.T) {
	m, err := NewManager(t.Context(), config.Config{Database: config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()
	d := linkedDevice(m)
	d.wac.Store.LIDs = m.container.LIDMap // what linking sets up
	var got []string
	d.broadcast = func(data []byte) {
		var fields map[string]any
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Error(err)
		}
		if fields["device_id"] != ownNumber || fields["time"] == nil {
			t.Errorf("incomplete event %s", data)
		}
		for _, name := range []string{"device_id", "time", "sender", "push_name"} {
			delete(fields, name)
		}
		rest, _ := json.Marshal(fields) // sorted by name
		got = append(got, string(rest))
	}

	now := time.Now()
	budi, sari := types.NewJID("628333", types.DefaultUserServer), types.NewJID("628222", types.DefaultUserServer)
	group := types.NewJID("120363", types.GroupServer)
	image := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("look"), Mimetype: proto.String("image/jpeg")}}
	reply := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("yes"), ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String("M1")}}}
	reaction := func(emoji string) *waE2E.Message {
		return &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Key: &waCommon.MessageKey{ID: proto.String("M1")}, Text: proto.String(emoji)}}
	}
	from := types.MessageSource{Chat: budi, Sender: budi}
	call := types.BasicCallMeta{From: budi, CallCreator: budi, CallID: "C1", Timestamp: now}

	for _, c := range []struct {
		name string
		evt  any
		want string // events separated by a space
	}{
		{"text", incoming("M1", budi, budi, now, textMessage("hi")),
			`{"chat":"628333@s.whatsapp.net","event":"message","from":"628333","message":"hi","message_id":"M1"}`},
		{"image", incoming("M2", budi, budi, now, image),
			`{"caption":"look","chat":"628333@s.whatsapp.net","event":"message","from":"628333","media_mime":"image/jpeg","media_type":"image","message_id":"M2"}`},
		{"reply", incoming("M3", budi, budi, now, reply),
			`{"chat":"628333@s.whatsapp.net","event":"message","from":"628333","message":"yes","message_id":"M3","quoted_id":"M1"}`},
		{"sticker", incoming("M4", budi, budi, now, &waE2E.Message{StickerMessage: &waE2E.StickerMessage{Mimetype: proto.String("image/webp")}}),
			`{"chat":"628333@s.whatsapp.net","event":"message","from":"628333","media_mime":"image/webp","media_type":"sticker","message_id":"M4"}`},
		{"sent from the phone", incoming("O1", budi, own, now, textMessage("hello")),
			`{"chat":"628333@s.whatsapp.net","event":"message_sent","from":"` + ownNumber + `","from_me":true,"message":"hello","message_id":"O1"}`},
		{"own status", incoming("S1", types.StatusBroadcastJID, own, now, textMessage("status")), ``},
		{"reaction", incoming("R1", budi, budi, now, reaction("+")),
			`{"chat":"628333@s.whatsapp.net","event":"reaction","from":"628333","message_id":"M1","reaction":"+"}`},
		{"reaction taken back", incoming("R2", budi, budi, now, reaction("")),
			`{"chat":"628333@s.whatsapp.net","event":"reaction","from":"628333","message_id":"M1","reaction":""}`},
		{"edit", incoming("E1", budi, budi, now, protocol(waE2E.ProtocolMessage_MESSAGE_EDIT, "M1", textMessage("hi!"))),
			`{"chat":"628333@s.whatsapp.net","event":"message_edited","from":"628333","message":"hi!","message_id":"M1"}`},
		{"deletion", incoming("E2", budi, budi, now, protocol(waE2E.ProtocolMessage_REVOKE, "M1", nil)),
			`{"chat":"628333@s.whatsapp.net","event":"message_deleted","from":"628333","message_id":"M1"}`},
		{"group text", incoming("G1", group, budi, now, textMessage("all")),
			`{"chat":"120363@g.us","event":"message","from":"628333","is_group":true,"message":"all","message_id":"G1"}`},
		{"edit of someone else's message", incoming("E3", group, sari, now, protocol(waE2E.ProtocolMessage_MESSAGE_EDIT, "G1", textMessage("forged"))), ``},
		{"deletion from another chat", incoming("E4", budi, budi, now, protocol(waE2E.ProtocolMessage_REVOKE, "G1", nil)), ``},
		{"delivered", &events.Receipt{MessageSource: from, MessageIDs: []string{"O1", "O2"}, Timestamp: now},
			`{"chat":"628333@s.whatsapp.net","event":"receipt","from":"628333","message_ids":["O1","O2"],"status":"delivered"}`},
		{"read", &events.Receipt{MessageSource: types.MessageSource{Chat: group, Sender: sari, IsGroup: true}, MessageIDs: []string{"O1"}, Timestamp: now, Type: types.ReceiptTypeRead},
			`{"chat":"120363@g.us","event":"receipt","from":"628222","is_group":true,"message_ids":["O1"],"status":"read"}`},
		{"other receipts", &events.Receipt{MessageSource: from, MessageIDs: []string{"O1"}, Timestamp: now, Type: types.ReceiptTypeRetry}, ``},
		{"offline", &events.Presence{From: budi, Unavailable: true}, `{"available":false,"event":"presence","from":"628333"}`},
		{"group changes", &events.GroupInfo{JID: group, Sender: &budi, Timestamp: now, Join: []types.JID{sari}, Name: &types.GroupName{Name: "New"}, Announce: &types.GroupAnnounce{}},
			`{"action":"member_joined","chat":"120363@g.us","event":"group","from":"628333","is_group":true,"participants":["628222"]} ` +
				`{"action":"name","chat":"120363@g.us","event":"group","from":"628333","is_group":true,"value":"New"} ` +
				`{"action":"announce_only","chat":"120363@g.us","event":"group","from":"628333","is_group":true,"value":"off"}`},
		{"video call", &events.CallOffer{BasicCallMeta: call, Data: &waBinary.Node{Content: []waBinary.Node{{Tag: "video"}}}},
			`{"call_id":"C1","chat":"628333@s.whatsapp.net","event":"call","from":"628333","status":"ringing","video":true}`},
		{"end of a call", &events.CallTerminate{BasicCallMeta: call, Reason: "timeout"},
			`{"call_id":"C1","chat":"628333@s.whatsapp.net","event":"call","from":"628333","reason":"timeout","status":"ended"}`},
		{"connected", &events.Connected{}, `{"event":"connection","status":"connected"}`},
		{"logged out", &events.LoggedOut{}, `{"event":"connection","status":"logged_out"}`},
	} {
		got = nil
		d.handleEvent(c.evt)
		own := got[:0:0]
		for _, event := range got {
			if !strings.Contains(event, `"event":"chat`) { // for the dashboard
				own = append(own, event)
			}
		}
		if joined := strings.Join(own, " "); joined != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, joined, c.want)
		}
	}

	got = nil
	d.wac.Store.ID = nil
	d.handleEvent(&events.Disconnected{})
	if len(got) != 0 {
		t.Errorf("a number that isn't linked sent %v", got)
	}
}

func TestPollVote(t *testing.T) {
	poll := &events.Message{Message: (&whatsmeow.Client{}).BuildPollCreation("Lunch?", []string{"Rice", "Noodles"}, 0)}
	if len(poll.Message.GetMessageContextInfo().GetMessageSecret()) != 32 {
		t.Error("nobody could vote in this poll")
	}
	vote := &waE2E.PollVoteMessage{SelectedOptions: whatsmeow.HashPollOptions([]string{"Noodles"})}
	if got := chosenOptions(poll, vote); len(got) != 1 || got[0] != "Noodles" {
		t.Errorf("chosen = %q", got)
	}
	none, _ := json.Marshal(webhookPayload{Options: new(chosenOptions(poll, &waE2E.PollVoteMessage{}))})
	if !strings.Contains(string(none), `"options":[]`) {
		t.Errorf("a vote taken back = %s", none)
	}
}

func TestWebhookEventChoice(t *testing.T) {
	got := make(chan string, 9)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- string(body)
	}))
	defer srv.Close()
	m, err := NewManager(t.Context(), config.Config{Database: config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()
	d := linkedDevice(m)
	send := func(events ...string) (sent []string) {
		t.Helper()
		if err := m.UpdateIntegrations(t.Context(), func(s *Integrations) {
			s.Webhook = WebhookSettings{URL: srv.URL, Events: events, Template: "{{.Event}}"}
		}); err != nil {
			t.Fatal(err)
		}
		for _, event := range WebhookEvents {
			d.postWebhook(webhookPayload{Event: event}, nil)
		}
		for len(got) > 0 {
			sent = append(sent, <-got)
		}
		return sent
	}
	// Apps that never chose events keep getting only what they got before.
	if sent := send(); strings.Join(sent, " ") != "message presence" {
		t.Errorf("without a choice: %v", sent)
	}
	if sent := send("receipt", "call"); strings.Join(sent, " ") != "receipt call" {
		t.Errorf("chosen: %v", sent)
	}
}
