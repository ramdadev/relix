package whatsapp

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow"
	waLog "go.mau.fi/whatsmeow/util/log"
)

func TestDeviceLabel(t *testing.T) {
	ctx := t.Context()
	db := config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}
	m, err := NewManager(ctx, db, "", "", "", nil, config.AIConfig{}, config.ChatwootConfig{}, config.N8nConfig{})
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
