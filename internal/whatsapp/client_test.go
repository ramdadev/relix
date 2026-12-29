package whatsapp

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestPhoneJID(t *testing.T) {
	d := &device{}
	lid := types.NewJID("99887766", types.HiddenUserServer)
	phone := types.NewJID("628111222333", types.DefaultUserServer)
	group := types.NewJID("120363000000000001", types.GroupServer)

	if got := d.phoneJID(lid, phone); got != phone {
		t.Errorf("hidden ID with a known number = %s, want %s", got, phone)
	}
	if got := d.phoneJID(group, phone); got != group {
		t.Errorf("group = %s, want %s", got, group)
	}
}

func TestMessageAddress(t *testing.T) {
	lid := types.NewJID("99887766", types.HiddenUserServer)
	evt := &events.Message{}
	evt.Info.Chat, evt.Info.Sender = lid, lid
	d := &device{msgCache: map[string]*events.Message{"IN": evt}}

	if chat, sender, received := d.messageAddress("IN", "628111222333", "628111222333"); chat != lid || sender != lid || !received {
		t.Errorf("received message = %s, %s, %v; want its original address", chat, sender, received)
	}
	phone := types.NewJID("628111222333", types.DefaultUserServer)
	if chat, sender, received := d.messageAddress("OUT", "628111222333", ""); chat != phone || !sender.IsEmpty() || received {
		t.Errorf("unknown message = %s, %s, %v; want the caller's values", chat, sender, received)
	}
}
