package whatsapp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

func TestDeviceLabel(t *testing.T) {
	ctx := t.Context()
	db := config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}
	m, err := NewManager(ctx, config.Config{Database: db})
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()

	const phone = "628111222333"
	d := &device{id: phone, wac: whatsmeow.NewClient(m.container.NewDevice(), waLog.Noop)}
	m.linked[phone] = d

	for _, label := range []string{"Store", "Online store", ""} {
		if err := m.SetDeviceLabel(ctx, phone, label); err != nil {
			t.Fatal(err)
		}
		if info, _ := m.DeviceStatus(phone); info.Label != label {
			t.Errorf("status label = %q, want %q", info.Label, label)
		}
		if got := m.loadLabel(context.Background(), phone); got != label {
			t.Errorf("stored label = %q, want %q", got, label)
		}
	}

	// Linking keeps a label chosen up front, and restores the old one otherwise.
	m.linkLabel(&device{label: "Support"}, phone)
	relinked := &device{}
	m.linkLabel(relinked, phone)
	if relinked.label != "Support" {
		t.Errorf("relinked label = %q, want %q", relinked.label, "Support")
	}

	if err := m.SetDeviceLabel(ctx, "nope", "x"); err == nil {
		t.Error("labelling an unknown device should fail")
	}
}

func TestLinkedAt(t *testing.T) {
	jid := types.NewJID("628111222333", types.DefaultUserServer)
	want := time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)
	details, err := proto.Marshal(&waAdv.ADVDeviceIdentity{Timestamp: proto.Uint64(uint64(want.Unix()))})
	if err != nil {
		t.Fatal(err)
	}
	account := &waAdv.ADVSignedDeviceIdentity{Details: details}
	if got := linkedAt(&store.Device{ID: &jid, Account: account}); got == nil || !got.Equal(want) {
		t.Errorf("linked at %v, want %v", got, want)
	}
	for name, session := range map[string]*store.Device{
		"not linked yet": {Account: account},
		"no identity":    {ID: &jid},
		"unreadable":     {ID: &jid, Account: &waAdv.ADVSignedDeviceIdentity{Details: []byte{0xff}}},
	} {
		if got := linkedAt(session); got != nil {
			t.Errorf("%s: linked at %v, want nothing", name, got)
		}
	}
}
