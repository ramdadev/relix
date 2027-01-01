package whatsapp

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/matramdans/relix/config"
)

const (
	vaultCheckKey  = "encryption" // the setting that tells whether the key is the right one
	vaultCheckText = "relix"
)

// vault encrypts what people write before it goes into the database. The key is kept elsewhere,
// so a copy of the database alone doesn't reveal any chats.
type vault struct{ aead cipher.AEAD }

func newVault(key string) (*vault, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(raw) != 32 {
		return nil, errors.New("the encryption key must be 32 random bytes in base64, as made by: openssl rand -base64 32")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return &vault{aead}, err
}

// sealBytes encrypts data for one place in the database; it can't be read back from another.
// Empty stays empty, because queries look for that.
func (v *vault) sealBytes(data []byte, place ...string) []byte {
	if len(data) == 0 {
		return data
	}
	return v.aead.Seal(nil, nil, data, []byte(strings.Join(place, "\x00")))
}

func (v *vault) openBytes(data []byte, place ...string) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	return v.aead.Open(nil, nil, data, []byte(strings.Join(place, "\x00")))
}

func (v *vault) seal(text string, place ...string) string {
	return base64.RawStdEncoding.EncodeToString(v.sealBytes([]byte(text), place...))
}

func (v *vault) open(text string, place ...string) (string, error) {
	data, err := base64.RawStdEncoding.DecodeString(text)
	if err == nil {
		data, err = v.openBytes(data, place...)
	}
	if err != nil {
		return "", fmt.Errorf("decrypt %s: %w", place[len(place)-1], err)
	}
	return string(data), nil
}

// keyFile is where the key is kept when it isn't configured: next to the SQLite database,
// or in the working directory with PostgreSQL.
func keyFile(cfg config.DatabaseConfig) string {
	if driver, _ := databaseSource(cfg); driver != "sqlite" || cfg.DSN == "" {
		return "relix.key"
	}
	path, _, _ := strings.Cut(cfg.DSN, "?")
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".key"
}

func createKeyFile(path string) (string, error) {
	raw := make([]byte, 32)
	rand.Read(raw)
	key := base64.StdEncoding.EncodeToString(raw)
	return key, writeKeyFile(path, key)
}

// writeKeyFile stores a key that only the owner can read. It never replaces a file, and the
// key is on disk when it returns.
func writeKeyFile(path, key string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(key + "\n")
	return errors.Join(err, f.Sync(), f.Close())
}

// initVault loads the key, creating it the first time, and encrypts what older versions stored.
func (m *Manager) initVault(ctx context.Context, cfg config.DatabaseConfig) error {
	var check string
	err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT value FROM relix_settings WHERE name = ?`), vaultCheckKey).Scan(&check)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	key, source := cfg.EncryptionKey, "encryption_key"
	if key == "" {
		source = keyFile(cfg)
		data, err := os.ReadFile(source)
		switch {
		case err == nil:
			key = string(data)
		case !errors.Is(err, fs.ErrNotExist):
			return err
		case check != "":
			return fmt.Errorf("the messages in the database are encrypted, but their key %s is missing; put it back or set encryption_key. If it is lost, \"relix reset-encryption\" deletes those messages so Relix can start again", source)
		default:
			if key, err = createKeyFile(source); err != nil {
				return fmt.Errorf("create the encryption key: %w", err)
			}
			slog.Info("created the key that encrypts stored messages; back it up, but not together with the database", "file", source)
		}
	}
	if m.vault, err = newVault(key); err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	if check == "" {
		if check, err = m.encryptStored(ctx); err != nil {
			return fmt.Errorf("encrypt stored messages: %w", err)
		}
	}
	if _, err := m.vault.open(check, vaultCheckKey); err != nil {
		return fmt.Errorf("%s is not the key the messages in the database were encrypted with; use the original one. If it is lost, \"relix reset-encryption\" deletes those messages so Relix can start again", source)
	}
	return nil
}

// encryptStored encrypts everything stored so far and returns the check for the key, all or nothing.
func (m *Manager) encryptStored(ctx context.Context) (string, error) {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	check := m.vault.seal(vaultCheckText, vaultCheckKey)
	res, err := tx.ExecContext(ctx, m.rewrite(`INSERT INTO relix_settings (name, value) VALUES (?, ?) ON CONFLICT (name) DO NOTHING`), vaultCheckKey, check)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil {
		return "", err
	} else if n == 0 { // another instance was first
		err = tx.QueryRowContext(ctx, m.rewrite(`SELECT value FROM relix_settings WHERE name = ?`), vaultCheckKey).Scan(&check)
		return check, err
	}

	var updates [][]any // the query and its arguments
	for _, table := range []string{"relix_scheduled_messages", "relix_message_queue"} {
		rows, err := tx.QueryContext(ctx, `SELECT id, message FROM `+table)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var id, message string
			if err := rows.Scan(&id, &message); err != nil {
				rows.Close()
				return "", err
			}
			updates = append(updates, []any{`UPDATE ` + table + ` SET message = ? WHERE id = ?`, m.vault.seal(message, id, "message"), id})
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return "", err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT device_id, id, text, sender_name, quoted, reactions, raw FROM relix_messages`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var device, id, text, name, quoted, reactions string
		var raw []byte
		if err := rows.Scan(&device, &id, &text, &name, &quoted, &reactions, &raw); err != nil {
			return "", err
		}
		updates = append(updates, []any{`UPDATE relix_messages SET text = ?, sender_name = ?, quoted = ?, reactions = ?, raw = ? WHERE device_id = ? AND id = ?`,
			m.vault.seal(text, device, id, "text"), m.vault.seal(name, device, id, "sender_name"), m.vault.seal(quoted, device, id, "quoted"),
			m.vault.seal(reactions, device, id, "reactions"), m.vault.sealBytes(raw, device, id, "raw"), device, id})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return "", err
	}
	for _, update := range updates {
		if _, err := tx.ExecContext(ctx, m.rewrite(update[0].(string)), update[1:]...); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}

	if len(updates) > 0 {
		slog.Info("encrypted the messages stored so far", "count", len(updates))
		vacuums := []string{`VACUUM`} // rewrites the file, without leftovers of the readable text
		if m.dbDriver == "pgx" {
			vacuums = []string{`VACUUM FULL relix_scheduled_messages`, `VACUUM FULL relix_message_queue`, `VACUUM FULL relix_messages`}
		}
		for _, query := range vacuums {
			if _, err := m.db.ExecContext(ctx, query); err != nil {
				slog.Warn("cleaning up after encrypting failed; readable leftovers may remain in the database files", "err", err)
			}
		}
	}
	return check, nil
}

// ResetEncryption deletes everything that needs the encryption key, for when it is lost.
func ResetEncryption(ctx context.Context, dbCfg config.DatabaseConfig) error {
	driver, dsn := databaseSource(dbCfg)
	if driver == "sqlite" {
		dsn += "&mode=rw" // fail instead of creating an empty database
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, query := range []string{
		`DELETE FROM relix_messages`,
		`DELETE FROM relix_scheduled_messages`,
		`DELETE FROM relix_message_queue`,
		`UPDATE relix_chat_info SET name = ''`,
		`DELETE FROM relix_ai_skills`,
		`DELETE FROM relix_ai_chats`,
		`DELETE FROM relix_broadcast_recipients`,
		`DELETE FROM relix_broadcasts`,
		`DELETE FROM relix_repeating_runs`,
		`DELETE FROM relix_repeating`,
		`DELETE FROM relix_stickers`,
		`DELETE FROM relix_settings WHERE name = '` + vaultCheckKey + `'`,
	} {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	return tx.Commit()
}
