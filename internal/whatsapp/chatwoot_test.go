package whatsapp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// fakeChatwoot answers like the parts of Chatwoot that Relix uses. Conversations have the ID of their contact.
type fakeChatwoot struct {
	mu       sync.Mutex
	contacts []map[string]any
	chats    map[int]map[string]any
	log      []string // messages and status changes
	busy     int      // requests to refuse before it works again
}

func (f *fakeChatwoot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/rails/active_storage/photo.png" {
		if r.Header.Get("api_access_token") != "" {
			f.log = append(f.log, "the token leaked")
		}
		w.Header().Set("Content-Type", "image/png")
		io.WriteString(w, "png")
		return
	}
	if r.Header.Get("api_access_token") != "token" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	answer := func(v any) { json.NewEncoder(w).Encode(v) }
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/accounts/1/")
	body := map[string]any{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		r.ParseMultipartForm(1 << 20)
		for name, values := range r.MultipartForm.Value {
			body[name] = values[0]
		}
		body["file"] = r.MultipartForm.File["attachments[]"][0].Filename
	} else {
		json.NewDecoder(r.Body).Decode(&body)
	}
	var id, message int
	switch {
	case path == "inboxes/2":
		answer(map[string]any{"channel_type": "Channel::Api"})
	case path == "inboxes/3":
		answer(map[string]any{"channel_type": "Channel::WebWidget"})
	case f.busy > 0:
		f.busy--
		w.WriteHeader(http.StatusBadGateway)
	case path == "contacts/search":
		answer(map[string]any{"payload": f.contacts}) // more than what was asked for
	case path == "contacts":
		body["id"] = len(f.contacts) + 1
		f.contacts = append(f.contacts, body)
		answer(map[string]any{"payload": map[string]any{"contact": body}})
	case path == "conversations":
		id = int(body["contact_id"].(float64))
		body["id"], body["status"] = id, "open"
		f.chats[id] = body
		answer(body)
	case scan(path, "contacts/%d/conversations", &id):
		list := []any{}
		if chat := f.chats[id]; chat != nil {
			list = append(list, chat)
		}
		answer(map[string]any{"payload": list})
	case r.Method == http.MethodPatch && scan(path, "conversations/%d/messages/%d", &id, &message):
		f.log = append(f.log, fmt.Sprint(id, " #", message, " ", body["status"], " ", body["external_error"]))
	case r.Method == http.MethodGet && scan(path, "conversations/%d/messages", &id):
		answer(map[string]any{"payload": []any{}})
	case scan(path, "conversations/%d/messages", &id):
		if body["file"] == "bad.exe" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		line := fmt.Sprintf("%d %s %s %q", id, body["message_type"], body["source_id"], body["content"])
		if body["file"] != nil {
			line += fmt.Sprint(" ", body["file"])
		}
		f.log = append(f.log, line)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func scan(path, format string, ids ...any) bool {
	n, _ := fmt.Sscanf(path, format, ids...)
	return n == len(ids) && path == fmt.Sprintf(format, deref(ids)...)
}

func deref(ids []any) []any {
	values := make([]any, len(ids))
	for i, id := range ids {
		values[i] = *id.(*int)
	}
	return values
}

func TestChatwoot(t *testing.T) {
	delays := chatwootRetryDelays
	chatwootRetryDelays = []time.Duration{time.Millisecond}
	defer func() { chatwootRetryDelays = delays }()

	ctx := t.Context()
	m, err := NewManager(ctx, config.Config{Database: config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()
	d := linkedDevice(m)
	var sent []string
	var sendError error
	d.transmit = func(_ context.Context, to types.JID, msg *waE2E.Message) (whatsmeow.SendResponse, error) {
		if sendError != nil {
			return whatsmeow.SendResponse{}, sendError
		}
		kind, text, _, _ := describe(msg)
		sent = append(sent, fmt.Sprintf("%s %s %q", to.User, kind, text))
		return whatsmeow.SendResponse{ID: fmt.Sprint("OUT", len(sent)), Timestamp: time.Now()}, nil
	}
	d.upload = func(context.Context, []byte, whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		return whatsmeow.UploadResponse{}, nil
	}
	d.download = func(context.Context, *waE2E.Message) ([]byte, error) { return []byte("data"), nil }

	fake := &fakeChatwoot{chats: map[int]map[string]any{}, contacts: []map[string]any{{"id": 1, "phone_number": "+6283334"}}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	use := func(token string, inbox int) error {
		return m.UpdateIntegrations(ctx, func(s *Integrations) {
			s.Chatwoot.URL, s.Chatwoot.APIKey, s.Chatwoot.AccountID, s.Chatwoot.InboxID = srv.URL, token, 1, inbox
		})
	}
	for name, err := range map[string]error{"token": use("nope", 2), "inbox type": use("token", 3), "inbox": use("token", 4)} {
		if err == nil {
			t.Errorf("a wrong %s was accepted", name)
		}
	}
	if err := use("token", 2); err != nil {
		t.Fatal(err)
	}

	// settled waits for the work in the background and returns what is new.
	settled := func(list *[]string) string {
		t.Helper()
		for range 500 {
			m.chatwoot.mu.Lock()
			busy := len(m.chatwoot.lanes) > 0
			m.chatwoot.mu.Unlock()
			if !busy {
				fake.mu.Lock()
				defer fake.mu.Unlock()
				all := strings.Join(*list, "\n")
				*list = nil
				return all
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("still busy")
		return ""
	}
	budi, group := types.NewJID("628333", types.DefaultUserServer), types.NewJID("120363", types.GroupServer)
	document := func(name string) *waE2E.Message {
		return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{FileName: proto.String(name), Mimetype: proto.String("application/x"), Caption: proto.String("look")}}
	}
	now := time.Now()
	fake.busy = 1 // the first attempt fails
	for _, c := range []struct {
		name string
		do   func()
		want string
	}{
		{"sent by Relix without a conversation", func() { m.SendText(ctx, ownNumber, "628333", "promo", "", "") }, ``},
		{"incoming", func() { d.handleEvent(incoming("M1", budi, budi, now, textMessage("hi"))) }, `2 incoming M1 "hi"`},
		{"from the phone", func() { d.handleEvent(incoming("M2", budi, own, now, textMessage("hello"))) }, `2 outgoing M2 "hello"`},
		{"sent by Relix", func() { m.SendText(ctx, ownNumber, "628333", "auto", "", "") }, `2 outgoing OUT2 "auto"`},
		{"document", func() { d.handleEvent(incoming("M3", budi, budi, now, document("a.pdf"))) }, `2 incoming M3 "look" a.pdf`},
		{"refused document", func() { d.handleEvent(incoming("M4", budi, budi, now, document("bad.exe"))) },
			`2 incoming M4 "[Chatwoot doesn't accept this file: open it on the phone]\nlook"`},
		{"group", func() { d.handleEvent(incoming("G1", group, budi, now, textMessage("hi all"))) }, `3 incoming G1 "**Name of 628333**\nhi all"`},
		{"status", func() { d.handleEvent(incoming("S1", types.StatusBroadcastJID, own, now, textMessage("status"))) }, ``},
		{"reaction", func() {
			d.handleEvent(incoming("R1", budi, budi, now, &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Text: proto.String("+")}}))
		}, ``},
	} {
		c.do()
		if got := settled(&fake.log); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
	if phone := fake.contacts[1]["phone_number"]; phone != "+628333" {
		t.Errorf("contact with phone %v", phone)
	}

	// From an agent.
	token := m.Integrations().Chatwoot.WebhookToken
	hook := func(event, fields string) {
		t.Helper()
		body := fmt.Sprintf(`{"event":%q,"account":{"id":1},"inbox":{"id":2},"message_type":"outgoing","sender":{"type":"user"},
			"conversation":{"id":2,"contact_inbox":{"source_id":"%s/628333@s.whatsapp.net"}},%s}`, event, ownNumber, fields)
		if err := m.ChatwootWebhook(token, []byte(body)); err != nil {
			t.Error(err)
		}
	}
	if err := m.ChatwootWebhook("nope", []byte(`{}`)); err != ErrChatwootToken {
		t.Errorf("a wrong token gives %v", err)
	}
	sent = nil
	for _, c := range []struct{ name, event, fields, want string }{
		{"text", "message_created", `"id":11,"content":"**hi**"`, `628333 text "*hi*"`},
		{"the same again", "message_created", `"id":11,"content":"**hi**"`, ``},
		{"private note", "message_created", `"id":12,"content":"secret","private":true`, ``},
		{"copied by Relix", "message_created", `"id":13,"content":"hello","source_id":"M2"`, ``},
		{"incoming", "message_created", `"id":14,"content":"hi","message_type":"incoming"`, ``},
		{"other inbox", "message_created", `"id":15,"content":"hi","inbox":{"id":9}`, ``},
		{"update", "message_updated", `"id":11,"content":"**hi**","status":"sent"`, ``},
		{"file", "message_created", `"id":16,"content":"look","attachments":[{"data_url":"http://0.0.0.0:3000/rails/active_storage/photo.png"}]`, `628333 image "look"`},
	} {
		hook(c.event, c.fields)
		if got := settled(&sent); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
	if got := settled(&fake.log); got != "" {
		t.Errorf("agents' messages came back: %s", got)
	}
	d.handleEvent(&events.Receipt{MessageSource: types.MessageSource{Chat: budi, Sender: budi}, MessageIDs: []string{"OUT1"}, Type: types.ReceiptTypeRead})
	if got := settled(&fake.log); !strings.HasPrefix(got, "2 #") || !strings.Contains(got, " read") {
		t.Errorf("after a receipt: %s", got)
	}

	// A message that fails can be sent again.
	sendError = whatsmeow.ErrNotLoggedIn
	hook("message_created", `"id":20,"content":"later"`)
	if got := settled(&fake.log); got != "2 #20 failed This WhatsApp number is not connected to Relix." {
		t.Errorf("after a failure: %s", got)
	}
	sendError = nil
	hook("message_updated", `"id":20,"content":"later","status":"failed"`)
	hook("message_updated", `"id":20,"content":"later","status":"sent"`)
	if got := settled(&sent); got != `628333 text "later"` {
		t.Errorf("after trying again: %s", got)
	}

	// The AI stays out until the conversation is resolved.
	if !m.agentAnswers(ctx, ownNumber, budi) || m.agentAnswers(ctx, ownNumber, group) {
		t.Error("only the chat with the agent's answers belongs to the agent")
	}
	resolved := fmt.Sprintf(`{"event":"conversation_status_changed","account":{"id":1},"id":2,"inbox_id":2,"status":"resolved","contact_inbox":{"source_id":"%s/628333@s.whatsapp.net"}}`, ownNumber)
	if err := m.ChatwootWebhook(token, []byte(resolved)); err != nil || m.agentAnswers(ctx, ownNumber, budi) {
		t.Errorf("the AI doesn't answer again (%v)", err)
	}

	// Groups can be left out.
	if err := m.UpdateIntegrations(ctx, func(s *Integrations) { s.Chatwoot.SkipGroups = true }); err != nil {
		t.Fatal(err)
	}
	d.handleEvent(incoming("G2", group, budi, now, textMessage("hi all")))
	if got := settled(&fake.log); got != "" {
		t.Errorf("a group was copied: %s", got)
	}
	if status := m.ChatwootStatus(); status.Copied != 6 || status.Replies != 3 || status.LastWebhookAt == nil {
		t.Errorf("status = %+v", status)
	}
}

func TestChatwootOrder(t *testing.T) {
	var b chatwootBridge
	var mu sync.Mutex
	var got []int
	done := make(chan bool)
	for i := range 50 {
		b.enqueue("chat", func() {
			mu.Lock()
			got = append(got, i)
			mu.Unlock()
			if i == 49 {
				close(done)
			}
		})
	}
	<-done
	if !slices.IsSorted(got) || len(got) != 50 {
		t.Errorf("order = %v", got)
	}
}
