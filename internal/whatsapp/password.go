package whatsapp

import (
	"context"
	"database/sql"
	"errors"

	"github.com/matramdans/relix/config"
)

const dashboardPasswordKey = "dashboard_password"

// DashboardPassword returns the stored password hash, or "" when none has been set.
func (m *Manager) DashboardPassword(ctx context.Context) (string, error) {
	var hash string
	err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT value FROM relix_settings WHERE name = ?`), dashboardPasswordKey).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return hash, err
}

// CreateDashboardPassword stores the first password hash. It reports false when one already exists.
func (m *Manager) CreateDashboardPassword(ctx context.Context, hash string) (bool, error) {
	res, err := m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_settings (name, value) VALUES (?, ?)
		ON CONFLICT (name) DO NOTHING`), dashboardPasswordKey, hash)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ReplaceDashboardPassword swaps the old hash for a new one. It reports false when old is out of date.
func (m *Manager) ReplaceDashboardPassword(ctx context.Context, old, hash string) (bool, error) {
	res, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_settings SET value = ? WHERE name = ? AND value = ?`), hash, dashboardPasswordKey, old)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ClearDashboardPassword removes the password from the database without starting any device.
// It reports false when there was none.
func ClearDashboardPassword(ctx context.Context, dbCfg config.DatabaseConfig) (bool, error) {
	driver, dsn := databaseSource(dbCfg)
	if driver == "sqlite" {
		dsn += "&mode=rw" // fail instead of creating an empty database
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return false, err
	}
	defer db.Close()
	res, err := db.ExecContext(ctx, `DELETE FROM relix_settings WHERE name = '`+dashboardPasswordKey+`'`)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
