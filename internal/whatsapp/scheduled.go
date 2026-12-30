package whatsapp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.mau.fi/whatsmeow"
)

const (
	scheduleCheck = 30 * time.Second
	// How late a message may still go out, when the number or the server was offline.
	scheduledMaxLate = 24 * time.Hour
	scheduleTimeout  = 2 * time.Minute

	scheduledTooLate = "The number or the server was offline for more than 24 hours after the planned time."
)

type ScheduledMessage struct {
	ID          string     `json:"id"`
	DeviceID    string     `json:"device_id"`
	Phone       string     `json:"phone"`
	Message     string     `json:"message"`
	ScheduledAt time.Time  `json:"scheduled_at"`
	CreatedAt   time.Time  `json:"created_at"`
	SentAt      *time.Time `json:"sent_at,omitempty"`
	Status      string     `json:"status"` // pending, sending, sent, failed, cancelled
	Error       string     `json:"error,omitempty"`
}

// initSchedules creates the tables for repeating messages, and settles what was being sent
// when Relix stopped: sending it again could reach someone twice.
func (m *Manager) initSchedules(ctx context.Context) error {
	if rows, err := m.db.QueryContext(ctx, `SELECT error FROM relix_scheduled_messages LIMIT 1`); err == nil {
		rows.Close()
	} else if _, err := m.db.ExecContext(ctx, `ALTER TABLE relix_scheduled_messages ADD COLUMN error TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	for _, query := range []string{
		`CREATE TABLE IF NOT EXISTS relix_repeating (
			id         TEXT PRIMARY KEY,
			device_id  TEXT NOT NULL,
			phone      TEXT NOT NULL,
			data       TEXT NOT NULL,
			status     TEXT NOT NULL,
			next_at    BIGINT NOT NULL,
			sent       INTEGER NOT NULL DEFAULT 0,
			created_at BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS relix_repeating_runs (
			repeating_id TEXT NOT NULL,
			device_id    TEXT NOT NULL,
			due_at       BIGINT NOT NULL,
			status       TEXT NOT NULL,
			error        TEXT NOT NULL DEFAULT '',
			done_at      BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (repeating_id, due_at)
		)`,
	} {
		if _, err := m.db.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	now := time.Now()
	if _, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_scheduled_messages SET status = 'failed', error = ?, sent_at = ? WHERE status = 'sending'`), stoppedWhileSending, now.UTC()); err != nil {
		return err
	}
	_, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_repeating_runs SET status = ?, error = ?, done_at = ? WHERE status = ?`), runFailed, stoppedWhileSending, now.UnixMilli(), runSending)
	return err
}

func (m *Manager) ScheduleMessage(ctx context.Context, deviceID, phone, message string, scheduledAt time.Time) (*ScheduledMessage, error) {
	id := uuid.New().String()
	now := time.Now().UTC()
	_, err := m.db.ExecContext(ctx,
		m.rewrite(`INSERT INTO relix_scheduled_messages (id, device_id, phone, message, scheduled_at, created_at, status) VALUES (?, ?, ?, ?, ?, ?, 'pending')`),
		id, deviceID, phone, m.vault.seal(message, id, "message"), scheduledAt.UTC(), now,
	)
	if err != nil {
		return nil, err
	}
	return &ScheduledMessage{
		ID: id, DeviceID: deviceID, Phone: phone, Message: message,
		ScheduledAt: scheduledAt, CreatedAt: now, Status: "pending",
	}, nil
}

func (m *Manager) ListScheduledMessages(ctx context.Context, deviceID string) ([]ScheduledMessage, error) {
	rows, err := m.db.QueryContext(ctx,
		m.rewrite(`SELECT id, device_id, phone, message, scheduled_at, created_at, sent_at, status, error
		 FROM relix_scheduled_messages WHERE device_id = ? ORDER BY scheduled_at ASC`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScheduledMessage
	for rows.Next() {
		var s ScheduledMessage
		var sentAt sql.NullTime
		if err := rows.Scan(&s.ID, &s.DeviceID, &s.Phone, &s.Message, &s.ScheduledAt, &s.CreatedAt, &sentAt, &s.Status, &s.Error); err != nil {
			return nil, err
		}
		if s.Message, err = m.vault.open(s.Message, s.ID, "message"); err != nil {
			return nil, err
		}
		if sentAt.Valid {
			s.SentAt = &sentAt.Time
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (m *Manager) CancelScheduledMessage(ctx context.Context, id string) error {
	res, err := m.db.ExecContext(ctx,
		m.rewrite(`UPDATE relix_scheduled_messages SET status='cancelled' WHERE id=? AND status='pending'`), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("scheduled message not found or already sent: %s", id)
	}
	return nil
}

func (m *Manager) startScheduler(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(scheduleCheck)
		defer ticker.Stop()
		for {
			m.processScheduled(ctx, time.Now())
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// processScheduled sends what is due. Numbers don't wait for each other, but the messages of one
// number go out one after another.
func (m *Manager) processScheduled(ctx context.Context, now time.Time) {
	due := map[string][]func(){}
	if err := m.dueScheduled(ctx, now, due); err != nil {
		slog.Warn("reading the scheduled messages failed", "err", err)
	}
	if err := m.dueRepeating(ctx, now, due); err != nil {
		slog.Warn("reading the repeating messages failed", "err", err)
	}
	var all sync.WaitGroup
	for _, jobs := range due {
		all.Go(func() {
			for _, job := range jobs {
				if ctx.Err() != nil {
					return
				}
				job()
			}
		})
	}
	all.Wait()
}

func (m *Manager) dueScheduled(ctx context.Context, now time.Time, due map[string][]func()) error {
	rows, err := m.db.QueryContext(ctx,
		m.rewrite(`SELECT id, device_id, phone, message, scheduled_at FROM relix_scheduled_messages
		 WHERE status='pending' AND scheduled_at <= ? ORDER BY scheduled_at`), now.UTC())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, deviceID, phone, sealed string
		var at time.Time
		if err := rows.Scan(&id, &deviceID, &phone, &sealed, &at); err != nil {
			return err
		}
		due[deviceID] = append(due[deviceID], func() { m.sendScheduled(ctx, id, deviceID, phone, sealed, now.Sub(at)) })
	}
	return rows.Err()
}

func (m *Manager) sendScheduled(ctx context.Context, id, deviceID, phone, sealed string, late time.Duration) {
	finish := func(from, status, reason string) {
		var at any
		if status != "pending" {
			at = time.Now().UTC()
		}
		if _, err := m.db.ExecContext(context.WithoutCancel(ctx), m.rewrite(`UPDATE relix_scheduled_messages SET status = ?, error = ?, sent_at = ? WHERE id = ? AND status = ?`),
			status, reason, at, id, from); err != nil {
			slog.Warn("noting what happened to a scheduled message failed", "id", id, "err", err)
		}
	}
	if late > scheduledMaxLate {
		finish("pending", "failed", scheduledTooLate)
		return
	}
	if !m.isOnline(deviceID) {
		return // tried again at the next check
	}
	message, err := m.vault.open(sealed, id, "message")
	if err != nil {
		finish("pending", "failed", err.Error())
		return
	}
	res, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_scheduled_messages SET status = 'sending' WHERE id = ? AND status = 'pending'`), id)
	if err != nil {
		slog.Warn("a scheduled message has to wait", "id", id, "err", err)
		return
	}
	if taken, err := res.RowsAffected(); err != nil || taken == 0 { // cancelled just now
		return
	}
	switch retry, reason := m.sendPlanned(ctx, deviceID, phone, message); {
	case retry:
		finish("sending", "pending", "")
	case reason != "":
		finish("sending", "failed", reason)
	default:
		finish("sending", "sent", "")
	}
}

func (m *Manager) isOnline(deviceID string) bool {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	return ok && d.online()
}

// sendPlanned sends a text. retry means that it certainly didn't go out because the connection
// was gone; otherwise reason says why it failed, or is empty.
func (m *Manager) sendPlanned(ctx context.Context, deviceID, phone, message string) (retry bool, reason string) {
	ctx, cancel := context.WithTimeout(ctx, scheduleTimeout)
	defer cancel()
	_, err := m.SendText(ctx, deviceID, phone, message, "", "")
	switch {
	case err == nil:
		return false, ""
	case errors.Is(err, whatsmeow.ErrNotConnected) || errors.Is(err, whatsmeow.ErrNotLoggedIn):
		return true, ""
	case errors.Is(err, whatsmeow.ErrMessageTimedOut) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled):
		return false, noConfirmation
	}
	slog.Warn("sending a scheduled message failed", "device", deviceID, "err", err)
	return false, err.Error()
}
