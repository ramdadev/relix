package whatsapp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/matramdans/relix/config"
)

func TestAPIKey(t *testing.T) {
	db := config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "shop.db")}
	if key, file, _, err := APIKey(" my own long secret ", db); err != nil || key != "my own long secret" || file != "" {
		t.Errorf("configured = %q, %q, %v", key, file, err)
	}
	if _, _, _, err := APIKey("your-secret-key", db); err == nil {
		t.Error("the key from the example was accepted")
	}

	first, file, created, err := APIKey("", db)
	if err != nil || !created || len(first) < 20 || filepath.Base(file) != "shop-api.key" {
		t.Fatalf("first start = %q, %q, %v, %v", first, file, created, err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("key file = %v, %v", info, err)
	}
	if again, _, created, err := APIKey("  ", db); err != nil || created || again != first {
		t.Errorf("second start = %q, %v, %v", again, created, err)
	}
	if err := os.WriteFile(file, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if key, _, _, err := APIKey("", db); err == nil {
		t.Errorf("an empty file gave %q", key)
	}
}
