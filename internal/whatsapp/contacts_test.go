package whatsapp

import (
	"path/filepath"
	"testing"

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

	if _, err := m.Contacts(ctx, "nope", false); err == nil {
		t.Error("an unknown device should fail")
	}
}
