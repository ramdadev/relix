package whatsapp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/matramdans/relix/config"
)

func TestDeviceWebhook(t *testing.T) {
	ctx := t.Context()
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got <- r.URL.Path }))
	defer srv.Close()
	fallback, own := srv.URL+"/default", srv.URL+"/own"

	db := config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}
	m, err := NewManager(ctx, config.Config{Database: db, WebhookURL: fallback})
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()

	const phone = "628111222333"
	ds := m.container.NewDevice()
	d := m.newDevice(ds, phone, "", "")
	m.linked[phone] = d

	for _, step := range []struct{ set, use, path string }{
		{own, own, "/own"},
		{"", fallback, "/default"},
	} {
		info, err := m.SetDeviceWebhook(ctx, phone, step.set)
		if err != nil || info.WebhookURL != step.use || info.WebhookDefault != (step.set == "") {
			t.Errorf("set %q: %+v, %v", step.set, info, err)
		}
		if stored := m.loadWebhookURLs(ctx)[phone]; stored != step.set {
			t.Errorf("stored = %q, want %q", stored, step.set)
		}
		d.postWebhook(webhookPayload{Event: "message"}, []byte("{}"))
		if path := <-got; path != step.path {
			t.Errorf("event went to %s, want %s", path, step.path)
		}
	}
	if _, err := m.SetDeviceWebhook(ctx, "nope", own); err == nil {
		t.Error("an unknown device was accepted")
	}

	// What is chosen while linking is stored once the number is known.
	m.linkWebhook(m.newDevice(ds, "pending", "", own), phone)
	if stored := m.loadWebhookURLs(ctx)[phone]; stored != own {
		t.Errorf("stored after linking = %q", stored)
	}
}
