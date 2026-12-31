package whatsapp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/version"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.5.0", "1.4.0", true},
		{"1.10.0", "1.9.9", true},
		{"v2.0.0", "1.99.0", true},
		{"1.4.0", "1.4.0", false},
		{"1.4.0", "1.5.0", false},
		{"1.5.0", "dev", false},
		{"1.5.0-beta", "1.4.0", false},
	} {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestUpdates(t *testing.T) {
	var asked atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusOK)
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.URL.RawQuery != "" || r.UserAgent() != "relix" {
			t.Errorf("the request says too much: %s, %s", r.URL, r.UserAgent())
		}
		w.WriteHeader(int(status.Load()))
		w.Write([]byte(`{"tag_name":"v1.5.0"}`))
	}))
	defer github.Close()
	oldURL, oldVersion := latestReleaseURL, version.Version
	latestReleaseURL = github.URL
	t.Cleanup(func() { latestReleaseURL, version.Version = oldURL, oldVersion })

	ctx := t.Context()
	cfg := config.Config{Database: config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}}
	m, err := NewManager(ctx, cfg) // still "dev", so nothing runs in the background
	if err != nil {
		t.Fatal(err)
	}
	m.checkUpdates(ctx)
	if u := m.Updates(); asked.Load() != 0 || u.Supported || !u.Enabled || u.Available {
		t.Fatalf("an own build: asked %d times, %+v", asked.Load(), u)
	}

	version.Version = "1.4.0"
	defer func() { version.Version = oldVersion }()
	status.Store(http.StatusForbidden)
	m.checkUpdates(ctx)
	if u := m.Updates(); u.Available || u.CheckedAt != nil {
		t.Fatalf("after a failure: %+v", u)
	}
	status.Store(http.StatusOK)
	m.checkUpdates(ctx)
	m.checkUpdates(ctx)
	if u := m.Updates(); asked.Load() != 2 || !u.Available || u.Latest != "1.5.0" || u.URL != releasePage+"1.5.0" {
		t.Fatalf("asked %d times, %+v", asked.Load(), u)
	}

	if u, err := m.SetUpdates(ctx, false); err != nil || u.Enabled || u.Available || u.Latest != "" {
		t.Fatalf("turned off: %+v, %v", u, err)
	}
	if err := m.changeUpdates(ctx, func(s *updateState) { s.CheckedAt = time.Now().Add(-25 * time.Hour) }); err != nil {
		t.Fatal(err)
	}
	m.checkUpdates(ctx)
	if asked.Load() != 2 {
		t.Fatal("asked although it is turned off")
	}

	// By hand it works anyway, also right after the last time.
	if u, err := m.CheckUpdates(ctx); err != nil || u.Enabled || !u.Available || asked.Load() != 3 {
		t.Fatalf("by hand: %+v, %v, asked %d times", u, err, asked.Load())
	}
	status.Store(http.StatusForbidden)
	if _, err := m.CheckUpdates(ctx); err != ErrUpdateCheck || !m.Updates().Available {
		t.Errorf("GitHub refused: %v, %+v", err, m.Updates())
	}
	status.Store(http.StatusOK)
	if u, err := m.SetUpdates(ctx, false); err != nil || u.Available {
		t.Errorf("turned off again: %+v, %v", u, err)
	}
	if err := m.changeUpdates(ctx, func(s *updateState) { s.CheckedAt = time.Time{} }); err != nil {
		t.Fatal(err)
	}

	// The choice survives a restart, and turning it on looks at once.
	version.Version = oldVersion
	if _, err := m.CheckUpdates(ctx); err != ErrOwnBuild {
		t.Errorf("an own build by hand: %v", err)
	}
	again, err := NewManager(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	version.Version = "1.4.0"
	if again.Updates().Enabled {
		t.Error("turned on again by a restart")
	}
	if u, err := again.SetUpdates(ctx, true); err != nil || !u.Available || asked.Load() != 5 {
		t.Fatalf("turned on: %+v, %v, asked %d times", u, err, asked.Load())
	}
	version.Version = "1.5.0"
	if u := again.Updates(); u.Available {
		t.Errorf("after updating: %+v", u)
	}
}
