package whatsapp

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func testPlaces(t *testing.T, m *Manager) {
	ctx := t.Context()
	d := linkedDevice(m)
	defer delete(m.linked, ownNumber)
	d.wac.Store.Account = &waAdv.ADVSignedDeviceIdentity{
		Details: []byte("x"), AccountSignature: make([]byte, 64), AccountSignatureKey: make([]byte, 32), DeviceSignature: make([]byte, 64),
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(d.wac.Store.Save(ctx))
	defer d.wac.Store.Delete(ctx)
	person := types.NewJID("628555001", types.DefaultUserServer)
	hidden := types.NewJID("99001", types.HiddenUserServer)
	group := types.NewJID("120363000000000077", types.GroupServer)
	must(d.wac.Store.LIDs.PutLIDMapping(ctx, hidden, person))
	d.handleEvent(incoming("PLACE1", person, person, time.Now(), textMessage("hi")))
	defer m.deleteMessages(ctx, ownNumber, `id = ?`, "PLACE1")

	online, sent := true, []string{}
	var sendError error
	d.online = func() bool { return online }
	d.changeState = func(_ context.Context, patch appstate.PatchInfo) error {
		sent = nil
		for _, change := range patch.Mutations {
			on := change.Value.GetPinAction().GetPinned() || change.Value.GetArchiveChatAction().GetArchived()
			sent = append(sent, change.Index[0]+" "+change.Index[1]+" "+strconv.FormatBool(on))
			if r := change.Value.GetArchiveChatAction().GetMessageRange(); r != nil && strings.Contains(change.Index[1], person.User) &&
				(len(r.Messages) != 1 || r.Messages[0].Key.GetID() != "PLACE1") {
				t.Errorf("archiving names the messages %v", r.Messages)
			}
		}
		return sendError
	}
	place := func() ChatPlace {
		t.Helper()
		chats, err := m.Chats(ctx, ownNumber)
		must(err)
		for _, c := range chats {
			if c.Chat == person.String() {
				return c.ChatPlace
			}
		}
		t.Fatal("the chat is gone")
		return ChatPlace{}
	}
	yes, no := proto.Bool(true), proto.Bool(false)
	change := func(chat types.JID, pinned, archived *bool, want ChatPlace, wantErr error) {
		t.Helper()
		got, err := m.PlaceChat(ctx, ownNumber, chat.String(), pinned, archived)
		if got != want || !errors.Is(err, wantErr) {
			t.Errorf("PlaceChat = %+v, %v; want %+v, %v", got, err, want, wantErr)
		}
	}
	wantSent := func(want ...string) {
		t.Helper()
		if !slices.Equal(sent, want) {
			t.Errorf("sent %q, want %q", sent, want)
		}
	}

	// Pinned and archived on the phone, under either address.
	settings := d.wac.Store.ChatSettings
	must(settings.PutPinned(ctx, hidden, true)) // as whatsmeow does when a number is linked
	if got := place(); !got.Pinned || got.Archived {
		t.Errorf("pinned before linking = %+v", got)
	}
	d.handleEvent(&events.Archive{JID: person, Action: &waSyncAction.ArchiveChatAction{Archived: yes}})
	if got := place(); got.Pinned || !got.Archived {
		t.Errorf("archived on the phone = %+v", got)
	}
	d.handleEvent(&events.Archive{JID: hidden, Action: &waSyncAction.ArchiveChatAction{Archived: no}})
	d.handleEvent(&events.Pin{JID: hidden, Action: &waSyncAction.PinAction{Pinned: no}})
	if got := place(); got != (ChatPlace{}) {
		t.Errorf("neither anymore = %+v", got)
	}

	// Muted on the phone.
	for _, until := range []time.Time{store.MutedForever, time.Now().Add(time.Hour), time.Now().Add(-time.Hour), {}} {
		must(settings.PutMutedUntil(ctx, hidden, until)) // as whatsmeow does before the event
		d.handleEvent(&events.Mute{JID: hidden})
		if got, want := place().Muted, until.Equal(store.MutedForever) || until.After(time.Now()); got != want {
			t.Errorf("muted until %v = %v", until, got)
		}
	}

	// From Relix, for both addresses.
	change(person, yes, nil, ChatPlace{Pinned: true}, nil)
	wantSent("pin_v1 "+hidden.String()+" true", "pin_v1 "+person.String()+" true")
	change(person, nil, yes, ChatPlace{Archived: true}, nil)
	wantSent("archive "+hidden.String()+" true", "pin_v1 "+hidden.String()+" false", "archive "+person.String()+" true", "pin_v1 "+person.String()+" false")
	if got := place(); got != (ChatPlace{Archived: true}) {
		t.Errorf("archived = %+v", got)
	}
	change(hidden, yes, nil, ChatPlace{Pinned: true}, nil) // out of the archive
	wantSent("archive "+hidden.String()+" false", "pin_v1 "+hidden.String()+" true", "archive "+person.String()+" false", "pin_v1 "+person.String()+" true")
	sent = nil
	change(person, yes, nil, ChatPlace{Pinned: true}, nil)
	change(person, nil, nil, ChatPlace{Pinned: true}, nil)
	wantSent()
	change(person, yes, yes, ChatPlace{Pinned: true}, ErrPinArchived)
	change(types.StatusBroadcastJID, yes, nil, ChatPlace{}, ErrNotPinnable)

	online = false
	change(person, no, nil, ChatPlace{Pinned: true}, ErrOffline)
	online, sendError = true, errors.New("refused")
	change(person, no, nil, ChatPlace{Pinned: true}, sendError)
	if got := place(); !got.Pinned {
		t.Error("a refused change was kept")
	}
	sendError = nil

	// WhatsApp's limit. Four chats pinned on the phone mean WhatsApp Plus.
	pin := func(n int) {
		must(settings.PutPinned(ctx, types.NewJID("62855510"+strconv.Itoa(n), types.DefaultUserServer), true))
	}
	pin(1)
	pin(2)
	change(group, yes, nil, ChatPlace{}, ErrTooManyPinned)
	pin(3)
	change(group, yes, nil, ChatPlace{Pinned: true}, nil)
	wantSent("pin_v1 " + group.String() + " true")
	for n := range 15 {
		pin(n + 10)
	}
	change(types.NewJID("628555199", types.DefaultUserServer), yes, nil, ChatPlace{}, ErrTooManyPinned)

	// Deleting a chat, for both addresses. A refused or offline delete keeps everything.
	deleted := []string{}
	d.changeState = func(_ context.Context, patch appstate.PatchInfo) error {
		deleted = nil
		for _, change := range patch.Mutations {
			keys := change.Value.GetDeleteChatAction().GetMessageRange().GetMessages()
			if len(keys) != 1 || keys[0].Key.GetID() != "PLACE2" || keys[0].Key.GetRemoteJID() != change.Index[1] {
				t.Errorf("deleting names the messages %v", keys)
			}
			deleted = append(deleted, change.Index[0]+" "+change.Index[1])
		}
		return sendError
	}
	wantDelete := func(chat types.JID, want error, left int) {
		t.Helper()
		if err := m.DeleteChat(ctx, ownNumber, chat.String()); !errors.Is(err, want) {
			t.Errorf("DeleteChat = %v, want %v", err, want)
		}
		messages, _, err := m.ChatMessages(ctx, ownNumber, person.String(), "", 50)
		must(err)
		if len(messages) != left {
			t.Errorf("%d messages left, want %d", len(messages), left)
		}
	}
	other := types.NewJID("628555002", types.DefaultUserServer)
	now := time.Now()
	d.handleEvent(incoming("PLACE2", person, person, now.Add(time.Second), textMessage("bye")))
	d.handleEvent(incoming("PLACE3", other, other, now, textMessage("someone else")))
	defer m.deleteMessages(ctx, ownNumber, `id IN (?, ?)`, "PLACE3", "PLACE4")
	name := "Budi"
	_, err := m.UpdateChat(ctx, ownNumber, person.String(), &name, nil)
	must(err)
	online = false
	wantDelete(person, ErrOffline, 2)
	online, sendError = true, errors.New("refused")
	wantDelete(person, sendError, 2)
	sendError = nil
	wantDelete(types.StatusBroadcastJID, ErrNotPinnable, 2)
	wantDelete(hidden, nil, 0)
	if want := []string{"deleteChat " + hidden.String(), "deleteChat " + person.String()}; !slices.Equal(deleted, want) {
		t.Errorf("deleted %q, want %q", deleted, want)
	}
	wantDelete(person, ErrChatNotFound, 0)
	d.handleEvent(incoming("PLACE4", person, person, now.Add(time.Minute), textMessage("hi again")))
	if got := place(); got != (ChatPlace{}) {
		t.Errorf("a chat that started again = %+v", got)
	}
	chats, err := m.Chats(ctx, ownNumber)
	must(err)
	for _, want := range []types.JID{person, other} {
		if !slices.ContainsFunc(chats, func(c Chat) bool { return c.Chat == want.String() && (want != person || c.ChatInfo.Name == name) }) {
			t.Errorf("%s is missing or lost its name", want)
		}
	}
	name = ""
	_, err = m.UpdateChat(ctx, ownNumber, person.String(), &name, nil)
	must(err)
}
