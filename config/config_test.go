package config

import (
	"os"
	"testing"

	"github.com/spf13/viper"
)

func TestLoadFile(t *testing.T) {
	load := func() (*Config, error) {
		viper.Reset()
		return Load()
	}
	t.Cleanup(viper.Reset)
	t.Chdir(t.TempDir())
	write := func(name, content string) {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// The program is usually called relix too, and must not be taken for the settings.
	write("relix", "\x7fELF\x00\x01")
	if cfg, err := load(); err != nil || cfg.Port != 8080 {
		t.Fatalf("without a relix.yaml: %+v, %v", cfg, err)
	}
	write("relix.yaml", "port: 9000\napi_key: my own key\n")
	if cfg, err := load(); err != nil || cfg.Port != 9000 || cfg.APIKey != "my own key" {
		t.Fatalf("with a relix.yaml: %+v, %v", cfg, err)
	}
	write("relix.yaml", "api_key: [\n")
	if _, err := load(); err == nil {
		t.Error("a broken relix.yaml was ignored")
	}
}
