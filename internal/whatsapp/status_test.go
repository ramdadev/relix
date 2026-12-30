package whatsapp

import (
	"context"
	"encoding/binary"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/types"
)

func TestStatusAudience(t *testing.T) {
	ctx := t.Context()
	m, err := NewManager(ctx, config.Config{Database: config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()
	d := linkedDevice(m)
	store := d.wac.Store
	store.Account = &waAdv.ADVSignedDeviceIdentity{Details: []byte{1}, AccountSignature: make([]byte, 64), AccountSignatureKey: make([]byte, 32), DeviceSignature: make([]byte, 64)}
	if err := store.Save(ctx); err != nil { // replaces the contacts, like linking does
		t.Fatal(err)
	}
	d.limitStatuses()
	d.limitStatuses() // once is enough
	if inner, ok := store.Contacts.(audienceContacts); !ok {
		t.Fatal("contacts are not limited")
	} else if _, twice := inner.ContactStore.(audienceContacts); twice {
		t.Error("contacts are limited twice")
	}

	person := func(user string) types.JID { return types.NewJID(user, types.DefaultUserServer) }
	ani, lid, unknown := person("628111222"), types.NewJID("91", types.HiddenUserServer), types.NewJID("92", types.HiddenUserServer)
	bima, cici := person("628222333"), person("628333444")
	if err := store.LIDs.PutLIDMapping(ctx, lid, bima); err != nil {
		t.Fatal(err)
	}
	for _, jid := range []types.JID{ani, lid, unknown, cici} { // Bima is saved under the hidden ID
		if err := store.Contacts.PutContactName(ctx, jid, "", "Name"); err != nil {
			t.Fatal(err)
		}
	}
	recipients := func(a StatusAudience) ([]types.JID, *audience) {
		t.Helper()
		people, err := a.people()
		if err != nil {
			t.Fatal(err)
		}
		sending := ctx
		if people != nil {
			people.phone = func(jid types.JID) types.JID { return d.phoneJID(jid, types.EmptyJID) }
			sending = context.WithValue(ctx, audienceKey{}, people)
		}
		contacts, err := store.Contacts.GetAllContacts(sending)
		if err != nil {
			t.Fatal(err)
		}
		list := []types.JID{}
		for jid := range contacts {
			list = append(list, jid)
		}
		slices.SortFunc(list, func(a, b types.JID) int { return slices.Compare([]byte(a.User), []byte(b.User)) })
		return list, people
	}
	if got, _ := recipients(StatusAudience{}); len(got) != 4 {
		t.Errorf("everyone = %v", got)
	}
	got, people := recipients(StatusAudience{Only: []string{"+62 811-1999", "628222333@s.whatsapp.net"}})
	if len(got) != 1 || got[0] != lid {
		t.Errorf("only = %v", got)
	}
	if err := people.check(got); err == nil {
		t.Error("someone who can't be reached should be reported")
	}
	got, people = recipients(StatusAudience{Only: []string{"+62 811-1222", "628222333"}})
	if !slices.Equal(got, []types.JID{ani, lid}) || people.check(got) != nil {
		t.Errorf("only = %v, %v", got, people.check(got))
	}
	// Whoever is behind an unknown hidden ID could be the one left out.
	got, people = recipients(StatusAudience{Except: []string{"628222333"}})
	if !slices.Equal(got, []types.JID{ani, cici}) || people.check(got) != nil {
		t.Errorf("except = %v, %v", got, people.check(got))
	}
	// The phone's own list ignores the contacts, so the check has to catch it.
	for _, list := range [][]types.JID{{ani, bima}, {lid}, {unknown}, {}} {
		if people.check(list) == nil {
			t.Errorf("sending to %v should be refused", list)
		}
	}
	for _, a := range []StatusAudience{{Only: []string{}}, {Only: []string{"0811222333"}}, {Except: []string{"Budi"}}, {Except: []string{""}}, {Only: []string{"628111222"}, Except: []string{"628222333"}}} {
		if _, err := a.people(); err == nil {
			t.Errorf("%+v should be refused", a)
		}
	}
	if contacts, err := m.Contacts(ctx, ownNumber, false); err != nil || len(contacts) != 3 {
		t.Errorf("the contact list changed: %+v, %v", contacts, err)
	}
}

func TestStatusFiles(t *testing.T) {
	mp4 := append([]byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00mp42....mvhd"), make([]byte, 40)...)
	at := len(mp4) - 40
	binary.BigEndian.PutUint32(mp4[at+12:], 1000)
	binary.BigEndian.PutUint32(mp4[at+16:], 12500)
	ogg := append([]byte("OggS\x00\x02"), make([]byte, 22)...)
	ogg = append(ogg, "OpusHead........OggS\x00\x04"...)
	ogg = binary.LittleEndian.AppendUint64(ogg, 48000*7+100)
	if v, a := mp4Seconds(mp4), opusSeconds(ogg); v != 12 || a != 7 {
		t.Errorf("lengths = %d, %d", v, a)
	}
	if mp4Seconds([]byte("mvhd")) != 0 || opusSeconds([]byte("OggS")) != 0 {
		t.Error("a cut-off file has no length")
	}
	for _, tt := range []struct {
		kind, data string
		ok         bool
	}{
		{"video", string(mp4), true}, {"video", "\x00\x00\x00\x14ftypqt  \x00\x00", false}, {"video", "\x1a\x45\xdf\xa3webm.........", false},
		{"audio", string(ogg), true}, {"audio", "ID3\x03 an MP3 file", false}, {"audio", "OggS a Vorbis file", false},
		{"image", "\x89PNG\r\n\x1a\n", true}, {"image", "<html>", false}, {"text", "", false}, {"other", "x", false},
	} {
		_, err := statusMime(StatusPost{Kind: tt.kind, Data: []byte(tt.data)})
		if invalid := InvalidStatus(""); (err == nil) != tt.ok || (err != nil && !errors.As(err, &invalid)) {
			t.Errorf("%s %.12q = %v", tt.kind, tt.data, err)
		}
	}
}
