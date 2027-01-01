package whatsapp

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/types"
)

func TestContacts(t *testing.T) {
	ctx := t.Context()
	m, err := NewManager(ctx, config.Config{Database: config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()
	d := linkedDevice(m)
	d.wac.Store.Account = &waAdv.ADVSignedDeviceIdentity{Details: []byte{1}, AccountSignature: make([]byte, 64), AccountSignatureKey: make([]byte, 32), DeviceSignature: make([]byte, 64)}
	if err := d.wac.Store.Save(ctx); err != nil {
		t.Fatal(err)
	}
	store := d.wac.Store

	person := func(user string) types.JID { return types.NewJID(user, types.DefaultUserServer) }
	hidden := func(user string) types.JID { return types.NewJID(user, types.HiddenUserServer) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	push := func(jid types.JID, name string) {
		t.Helper()
		_, _, err := store.Contacts.PutPushName(ctx, jid, name)
		must(err)
	}
	must(store.Contacts.PutContactName(ctx, budi, "Budi", "Budi Santoso"))
	must(store.LIDs.PutLIDMapping(ctx, hidden("91"), budi))
	push(hidden("91"), "budi.s")
	must(store.LIDs.PutLIDMapping(ctx, hidden("92"), sari)) // saved under the hidden ID only
	must(store.Contacts.PutContactName(ctx, hidden("92"), "", "sari"))
	must(store.Contacts.PutContactName(ctx, hidden("93"), "", "No number"))
	must(store.Contacts.PutContactName(ctx, own, "", "Me"))
	push(person("628444"), "Stranger")

	name := func(value string) *string { return &value }
	label, err := m.SaveLabel(ctx, Label{Name: "Paid", Color: "green"})
	must(err)
	for chat, change := range map[string]struct {
		name   *string
		labels []string
	}{
		"628555":       {name: name("Added in Relix")},
		"628666":       {labels: []string{label.ID}},
		sari.String():  {name: name("Zara")},
		group.String(): {name: name("A group")},
		"94@lid":       {name: name("Hidden")},
		"628444":       {name: name("")},
	} {
		_, err := m.UpdateChat(ctx, ownNumber, chat, change.name, change.labels)
		must(err)
	}

	check := func(all bool, want ...Contact) {
		t.Helper()
		got, err := m.Contacts(ctx, ownNumber, all)
		must(err)
		if len(got) != len(want) {
			t.Fatalf("all=%v: got %+v, want %+v", all, got, want)
		}
		for i, w := range want {
			g := got[i]
			if g.Phone != w.Phone || g.JID != w.Phone+"@s.whatsapp.net" || g.Name != w.Name || g.ChatInfo.Name != w.ChatInfo.Name || g.Saved != w.Saved || g.Labels == nil {
				t.Errorf("all=%v: contact %d = %+v, want %+v", all, i, g, w)
			}
		}
	}
	labelled := Contact{Phone: "628666"}
	added := Contact{Phone: "628555", Name: "Added in Relix", ChatInfo: ChatInfo{Name: "Added in Relix"}}
	saved := Contact{Phone: budi.User, Name: "Budi Santoso", Saved: true}
	renamed := Contact{Phone: sari.User, Name: "Zara", ChatInfo: ChatInfo{Name: "Zara"}, Saved: true}
	check(false, labelled, added, saved, renamed)
	check(true, labelled, added, saved, Contact{Phone: "628444", Name: "Stranger"}, renamed)

	// Members of a group and who wrote there are called the same as in the contacts.
	members := d.withNames(ctx, &types.GroupInfo{JID: group, GroupName: types.GroupName{Name: "Shop team"}, Participants: []types.GroupParticipant{
		{JID: hidden("91"), LID: hidden("91")}, {JID: hidden("92"), PhoneNumber: sari}, {JID: person("628444")}, {JID: person("628666")}, {JID: hidden("99"), DisplayName: "+62***9"},
	}})
	for i, want := range []string{"Budi Santoso", "Zara", "Stranger", "", ""} {
		if got := members.Participants[i]; got.Name != want || len(got.Labels) != flag(i == 3) {
			t.Errorf("member %d = %q %v, want %q", i, got.Name, got.Labels, want)
		}
	}
	if data, err := json.Marshal(members); err != nil || !strings.Contains(string(data), `"Name":"Shop team"`) || strings.Count(string(data), `"Participants"`) != 1 || !strings.Contains(string(data), `"Name":"Zara"`) {
		t.Errorf("group = %s, %v", data, err)
	}
	must(store.Contacts.PutContactName(ctx, hidden("96"), "", "From the address book"))
	must(store.LIDs.PutLIDMapping(ctx, hidden("96"), person("628999")))
	push(person("628999"), "chosen by themselves")
	for id, sender := range map[string]types.JID{"WN1": budi, "WN2": sari, "WN3": person("628999"), "WN4": person("628000222")} {
		d.handleEvent(incoming(id, group, sender, time.Now(), textMessage("hi")))
	}
	written, _, err := m.ChatMessages(ctx, ownNumber, group.String(), "", 10)
	must(err)
	writers := map[string]string{}
	for _, msg := range written {
		writers[msg.ID] = msg.SenderName
	}
	if want := (map[string]string{"WN1": "Budi Santoso", "WN2": "Zara", "WN3": "From the address book", "WN4": "Name of 628000222"}); !maps.Equal(writers, want) {
		t.Errorf("writers = %v, want %v", writers, want)
	}
	m.deleteMessages(ctx, ownNumber, `chat = ?`, group.String())

	// Tagged people get the name used in Relix, or else their number.
	must(store.LIDs.PutLIDMapping(ctx, hidden("9500001"), person("628777")))
	must(store.LIDs.PutLIDMapping(ctx, hidden("9500002"), person("628555")))
	store.PushName = "Shop"
	for text, want := range map[string]string{
		"hi @9500001":                      "hi @+628777",
		"@9500002, @9500002 and @9500001!": "@Added in Relix, @Added in Relix and @+628777!",
		"@" + budi.User:                    "@Budi Santoso",
		"@" + own.User + " look":           "@Shop look",
		"@9509999 @628000111":              "@9509999 @628000111", // nobody we know
		"mail me@9500001 or x/@9500001":    "mail me@9500001 or x/@9500001",
	} {
		if got := d.mentions().replace(ctx, text); got != want {
			t.Errorf("%q = %q, want %q", text, got, want)
		}
	}
	// So does the chat with yourself.
	d.handleEvent(incoming("ME1", own, own, time.Now(), textMessage("a note")))
	chats, err := m.Chats(ctx, ownNumber)
	must(err)
	if i := slices.IndexFunc(chats, func(c Chat) bool { return c.Chat == own.String() }); i < 0 || chats[i].Name != "Shop" {
		t.Errorf("own chat is missing or has another name: %+v", chats)
	}
	m.deleteMessages(ctx, ownNumber, `id = ?`, "ME1")
	tagged := incoming("MT1", group, budi, time.Now(), textMessage("ask @9500002"))
	d.handleEvent(tagged)
	list, _, err := m.ChatMessages(ctx, ownNumber, group.String(), "", 10)
	must(err)
	if len(list) != 1 || list[0].Text != "ask @9500002" || list[0].Mentions["9500002"] != "Added in Relix" {
		t.Errorf("messages = %+v", list)
	}
	chats, err = m.Chats(ctx, ownNumber)
	must(err)
	if len(chats) != 1 || chats[0].LastMessage.Mentions["9500002"] != "Added in Relix" {
		t.Errorf("chats = %+v", chats)
	}

	if _, err := m.Contacts(ctx, "nope", false); err == nil {
		t.Error("an unknown device should fail")
	}
}
