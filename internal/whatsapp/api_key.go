package whatsapp

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/matramdans/relix/config"
)

// exampleAPIKeys are printed in the documentation, so anyone could try them.
var exampleAPIKeys = []string{"your-secret-key", "replace-with-your-secret"}

// APIKey returns the global API key: the configured one, or else one that Relix makes the
// first time and keeps in a file. The API is never without a key. The file name is "" when
// the key is configured.
func APIKey(configured string, dbCfg config.DatabaseConfig) (key, file string, created bool, err error) {
	if key = strings.TrimSpace(configured); key != "" {
		for _, example := range exampleAPIKeys {
			if key == example {
				return "", "", false, fmt.Errorf("api_key is still the example %q, which anyone can guess; choose your own, or remove it to let Relix make one", example)
			}
		}
		if len(key) < 16 {
			slog.Warn("api_key is short, so it could be guessed; use at least 16 random characters, or remove it to let Relix make one")
		}
		return key, "", false, nil
	}

	file = strings.TrimSuffix(keyFile(dbCfg), ".key") + "-api.key"
	data, err := os.ReadFile(file)
	switch {
	case err == nil:
		if key = strings.TrimSpace(string(data)); key == "" {
			return "", "", false, fmt.Errorf("%s is empty; delete it to let Relix make a new API key", file)
		}
		return key, file, false, nil
	case !errors.Is(err, fs.ErrNotExist):
		return "", "", false, err
	}
	key = rand.Text()
	if err := writeKeyFile(file, key); err != nil {
		return "", "", false, fmt.Errorf("save a new API key, or set api_key yourself: %w", err)
	}
	return key, file, true, nil
}
