package whatsapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	repeatingActive   = "active"
	repeatingPaused   = "paused"
	repeatingFinished = "finished"

	runSending = "sending" // only while the message is on its way to WhatsApp
	runSent    = "sent"
	runFailed  = "failed"
	runSkipped = "skipped"

	// The next one comes anyway, so these may be less late than a message that is sent once.
	repeatingMaxLate = time.Hour
	repeatingKeep    = 100 // runs of each message in the history

	repeatingTooLate   = "The number or the server was offline for more than an hour after the planned time."
	repeatingSkippedBy = "Skipped by you."
)

var (
	ErrNoRepeating    = errors.New("repeating message not found")
	ErrRepeatingState = errors.New("the repeating message can't be changed like that now")
)

// InvalidRepeating says what is wrong with a repeating message.
type InvalidRepeating string

func (e InvalidRepeating) Error() string { return string(e) }

// RepeatRule says when a message goes out.
type RepeatRule struct {
	Repeat   string   `json:"repeat"`             // daily, weekly or monthly
	Weekdays []string `json:"weekdays,omitempty"` // for weekly, such as monday
	Day      int      `json:"day,omitempty"`      // for monthly; shorter months use their last day
	Time     string   `json:"time"`               // 09:00
	TimeZone string   `json:"time_zone"`          // such as Asia/Jakarta; empty = the server's
	EndDate  string   `json:"end_date,omitempty"` // 2026-12-31, the last day it can go out
	MaxSent  int      `json:"max_sent,omitempty"` // stop after this many were sent; 0 = no limit
}

// repeatingData is the part that is encrypted.
type repeatingData struct {
	Message string `json:"message"`
	RepeatRule
}

type NewRepeating struct {
	Phone string `json:"phone"`
	repeatingData
}

type Repeating struct {
	ID    string `json:"id"`
	Phone string `json:"phone"`
	repeatingData
	Status    string        `json:"status"` // active, paused or finished
	Sent      int           `json:"sent"`
	Next      []time.Time   `json:"next"` // the next times, at most 3
	LastRun   *RepeatingRun `json:"last_run,omitempty"`
	CreatedAt time.Time     `json:"created_at"`
	nextAt    int64
}

// RepeatingRun is what happened at one of the planned times.
type RepeatingRun struct {
	DueAt  time.Time  `json:"due_at"`
	Status string     `json:"status"` // sent, failed or skipped
	Error  string     `json:"error,omitempty"`
	DoneAt *time.Time `json:"done_at,omitempty"`
}

var weekdayNames = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func (r *RepeatRule) check() error {
	switch r.Repeat {
	case "daily":
		r.Weekdays, r.Day = nil, 0
	case "weekly":
		r.Day = 0
		if len(r.Weekdays) == 0 {
			return InvalidRepeating("weekdays are required to repeat weekly")
		}
		var days []string
		for i, name := range r.Weekdays {
			r.Weekdays[i] = strings.ToLower(strings.TrimSpace(name))
			if !slices.Contains(weekdayNames, r.Weekdays[i]) {
				return InvalidRepeating("weekdays must be names such as monday")
			}
		}
		for i := range weekdayNames { // each once, from monday on
			if name := weekdayNames[(i+1)%7]; slices.Contains(r.Weekdays, name) {
				days = append(days, name)
			}
		}
		r.Weekdays = days
	case "monthly":
		r.Weekdays = nil
		if r.Day < 1 || r.Day > 31 {
			return InvalidRepeating("day must be 1 to 31 to repeat monthly")
		}
	default:
		return InvalidRepeating("repeat must be daily, weekly or monthly")
	}
	if _, err := clockMinutes(r.Time); err != nil {
		return InvalidRepeating("time must be a time such as 09:00")
	}
	if _, err := r.location(); err != nil {
		return InvalidRepeating("time_zone must be a name such as Asia/Jakarta")
	}
	if r.EndDate != "" {
		if _, err := time.Parse(time.DateOnly, r.EndDate); err != nil {
			return InvalidRepeating("end_date must be a date such as 2026-12-31")
		}
	}
	if r.MaxSent < 0 {
		return InvalidRepeating("max_sent can't be negative")
	}
	return nil
}

func (r RepeatRule) location() (*time.Location, error) {
	return BroadcastSettings{TimeZone: r.TimeZone}.location()
}

// after returns the first planned time after a moment, or false when there is none.
func (r RepeatRule) after(moment time.Time) (time.Time, bool) {
	loc, err := r.location()
	if err != nil {
		return time.Time{}, false
	}
	minutes, _ := clockMinutes(r.Time)
	y, mo, d := moment.In(loc).Date()
	for i := range 63 { // two months hold at least one of every rule
		date := time.Date(y, mo, d+i, 12, 0, 0, 0, time.UTC) // only the date counts
		switch r.Repeat {
		case "weekly":
			if !slices.Contains(r.Weekdays, weekdayNames[date.Weekday()]) {
				continue
			}
		case "monthly":
			last := time.Date(date.Year(), date.Month()+1, 0, 12, 0, 0, 0, time.UTC).Day()
			if date.Day() != min(r.Day, last) {
				continue
			}
		}
		if r.EndDate != "" && date.Format(time.DateOnly) > r.EndDate {
			return time.Time{}, false
		}
		if at := time.Date(date.Year(), date.Month(), date.Day(), minutes/60, minutes%60, 0, 0, loc); at.After(moment) {
			return at, true
		}
	}
	return time.Time{}, false
}

// Upcoming returns the next times, at most count, when sent messages went out so far.
func (r RepeatRule) Upcoming(moment time.Time, sent, count int) []time.Time {
	list := []time.Time{}
	if r.MaxSent > 0 {
		count = min(count, r.MaxSent-sent)
	}
	for len(list) < count {
		at, ok := r.after(moment)
		if !ok {
			break
		}
		list = append(list, at)
		moment = at
	}
	return list
}

// PreviewRepeating checks a rule and returns its next times.
func PreviewRepeating(r RepeatRule) ([]time.Time, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	return r.Upcoming(time.Now(), 0, 3), nil
}

// checkRepeating cleans up what someone entered, and returns the first time it goes out.
func (m *Manager) checkRepeating(deviceID string, n *NewRepeating, sent int, from time.Time) (time.Time, error) {
	m.mu.RLock()
	_, linked := m.linked[deviceID]
	m.mu.RUnlock()
	n.Message = strings.TrimSpace(n.Message)
	switch {
	case !linked:
		return time.Time{}, InvalidRepeating("link this number to WhatsApp first")
	case n.Message == "":
		return time.Time{}, InvalidRepeating("a message is required")
	case len([]rune(n.Message)) > maxBroadcastMessage:
		return time.Time{}, InvalidRepeating("the message is too long")
	}
	phone, err := recipientAddress(n.Phone)
	if err != nil {
		return time.Time{}, InvalidRepeating(err.Error())
	}
	n.Phone = phone
	if err := n.check(); err != nil {
		return time.Time{}, err
	}
	next := n.Upcoming(from, sent, 1)
	if len(next) == 0 {
		return time.Time{}, InvalidRepeating("this would never be sent; check when it ends")
	}
	return next[0], nil
}

func (m *Manager) sealRepeating(id string, data repeatingData) (string, error) {
	text, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	return m.vault.seal(string(text), id, "repeating"), nil
}

func (m *Manager) CreateRepeating(ctx context.Context, deviceID string, n NewRepeating) (Repeating, error) {
	next, err := m.checkRepeating(deviceID, &n, 0, time.Now())
	if err != nil {
		return Repeating{}, err
	}
	id := uuid.New().String()
	data, err := m.sealRepeating(id, n.repeatingData)
	if err != nil {
		return Repeating{}, err
	}
	if _, err := m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_repeating (id, device_id, phone, data, status, next_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`),
		id, deviceID, n.Phone, data, repeatingActive, next.UnixMilli(), time.Now().UnixMilli()); err != nil {
		return Repeating{}, err
	}
	return m.GetRepeating(ctx, deviceID, id)
}

// UpdateRepeating replaces everything but the history. A finished one starts again if the new
// rule leaves something to send; a paused one stays paused.
func (m *Manager) UpdateRepeating(ctx context.Context, deviceID, id string, n NewRepeating) (Repeating, error) {
	old, err := m.GetRepeating(ctx, deviceID, id)
	if err != nil {
		return Repeating{}, err
	}
	next, err := m.checkRepeating(deviceID, &n, old.Sent, old.settledUntil())
	if err != nil {
		return Repeating{}, err
	}
	data, err := m.sealRepeating(id, n.repeatingData)
	if err != nil {
		return Repeating{}, err
	}
	if _, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_repeating SET phone = ?, data = ?, next_at = ?, status = CASE WHEN status = ? THEN status ELSE ? END WHERE id = ?`),
		n.Phone, data, next.UnixMilli(), repeatingPaused, repeatingActive, id); err != nil {
		return Repeating{}, err
	}
	return m.GetRepeating(ctx, deviceID, id)
}

// ChangeRepeating pauses or resumes a repeating message, or skips its next time.
func (m *Manager) ChangeRepeating(ctx context.Context, deviceID, id, action string) (Repeating, error) {
	r, err := m.GetRepeating(ctx, deviceID, id)
	if err != nil {
		return r, err
	}
	var changed bool
	switch {
	case action == "pause" && r.Status == repeatingActive:
		changed, err = m.setRepeating(ctx, r, repeatingPaused, r.nextAt)
	case action == "resume" && r.Status == repeatingPaused:
		changed, err = m.advanceRepeating(ctx, r, r.settledUntil())
	case action == "skip" && r.Status == repeatingActive:
		if changed, err = m.advanceRepeating(ctx, r, time.UnixMilli(r.nextAt)); changed && err == nil {
			err = m.noteRun(ctx, deviceID, id, r.nextAt, runSkipped, repeatingSkippedBy)
		}
	case !slices.Contains([]string{"pause", "resume", "skip"}, action):
		return r, InvalidRepeating("the action must be pause, resume or skip")
	}
	if err != nil {
		return r, err
	}
	if !changed {
		return r, ErrRepeatingState
	}
	return m.GetRepeating(ctx, deviceID, id)
}

func (m *Manager) DeleteRepeating(ctx context.Context, deviceID, id string) error {
	res, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_repeating WHERE id = ? AND device_id = ?`), id, deviceID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNoRepeating)
	}
	_, err = m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_repeating_runs WHERE repeating_id = ?`), id)
	return err
}

// settledUntil is now, or a later time that was already skipped and has to stay skipped.
func (r Repeating) settledUntil() time.Time {
	now := time.Now()
	if r.LastRun != nil && r.LastRun.DueAt.After(now) {
		return r.LastRun.DueAt
	}
	return now
}

// setRepeating changes the state, unless something else changed it since r was read.
func (m *Manager) setRepeating(ctx context.Context, r Repeating, status string, nextAt int64) (bool, error) {
	res, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_repeating SET status = ?, next_at = ? WHERE id = ? AND status = ? AND next_at = ?`),
		status, nextAt, r.ID, r.Status, r.nextAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// advanceRepeating plans the first time after a moment, or finishes when there is none.
func (m *Manager) advanceRepeating(ctx context.Context, r Repeating, moment time.Time) (bool, error) {
	if next := r.Upcoming(moment, r.Sent, 1); len(next) > 0 {
		return m.setRepeating(ctx, r, repeatingActive, next[0].UnixMilli())
	}
	return m.setRepeating(ctx, r, repeatingFinished, 0)
}

const repeatingColumns = `SELECT id, phone, data, status, next_at, sent, created_at FROM relix_repeating `

func (m *Manager) scanRepeating(row interface{ Scan(...any) error }) (r Repeating, err error) {
	var data string
	var created int64
	if err = row.Scan(&r.ID, &r.Phone, &data, &r.Status, &r.nextAt, &r.Sent, &created); err != nil {
		return r, err
	}
	r.CreatedAt = time.UnixMilli(created).UTC()
	return r, m.openJSON(data, &r.repeatingData, r.ID, "repeating")
}

// complete adds what isn't stored with the message itself.
func (m *Manager) complete(ctx context.Context, r *Repeating) error {
	r.Next = []time.Time{}
	if r.Status == repeatingActive {
		r.Next = r.Upcoming(time.UnixMilli(r.nextAt-1), r.Sent, 3)
	}
	runs, err := m.runs(ctx, r.ID, 1)
	if len(runs) > 0 {
		r.LastRun = &runs[0]
	}
	return err
}

func (m *Manager) GetRepeating(ctx context.Context, deviceID, id string) (Repeating, error) {
	r, err := m.scanRepeating(m.db.QueryRowContext(ctx, m.rewrite(repeatingColumns+`WHERE id = ? AND device_id = ?`), id, deviceID))
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNoRepeating
	}
	if err != nil {
		return r, err
	}
	return r, m.complete(ctx, &r)
}

// ListRepeating returns the newest first.
func (m *Manager) ListRepeating(ctx context.Context, deviceID string) ([]Repeating, error) {
	rows, err := m.db.QueryContext(ctx, m.rewrite(repeatingColumns+`WHERE device_id = ? ORDER BY created_at DESC, id`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Repeating{}
	for rows.Next() {
		r, err := m.scanRepeating(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for i := range list {
		if err := m.complete(ctx, &list[i]); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// RepeatingRuns returns what happened so far, the latest first.
func (m *Manager) RepeatingRuns(ctx context.Context, deviceID, id string) ([]RepeatingRun, error) {
	if _, err := m.GetRepeating(ctx, deviceID, id); err != nil {
		return nil, err
	}
	return m.runs(ctx, id, repeatingKeep)
}

func (m *Manager) runs(ctx context.Context, id string, limit int) ([]RepeatingRun, error) {
	rows, err := m.db.QueryContext(ctx, m.rewrite(`SELECT due_at, status, error, done_at FROM relix_repeating_runs WHERE repeating_id = ? ORDER BY due_at DESC LIMIT ?`), id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []RepeatingRun{}
	for rows.Next() {
		var run RepeatingRun
		var due, done int64
		if err := rows.Scan(&due, &run.Status, &run.Error, &done); err != nil {
			return nil, err
		}
		run.DueAt = time.UnixMilli(due).UTC()
		if done > 0 {
			at := time.UnixMilli(done).UTC()
			run.DoneAt = &at
		}
		list = append(list, run)
	}
	return list, rows.Err()
}

// noteRun writes down what happened at a planned time, and forgets the oldest ones.
func (m *Manager) noteRun(ctx context.Context, deviceID, id string, due int64, status, reason string) error {
	if _, err := m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_repeating_runs (repeating_id, device_id, due_at, status, error, done_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (repeating_id, due_at) DO UPDATE SET status = excluded.status, error = excluded.error, done_at = excluded.done_at`),
		id, deviceID, due, status, reason, time.Now().UnixMilli()); err != nil {
		return err
	}
	_, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_repeating_runs WHERE repeating_id = ? AND due_at NOT IN
		(SELECT due_at FROM relix_repeating_runs WHERE repeating_id = ? ORDER BY due_at DESC LIMIT ?)`), id, id, repeatingKeep)
	return err
}

func (m *Manager) dueRepeating(ctx context.Context, now time.Time, due map[string][]func()) error {
	rows, err := m.db.QueryContext(ctx, m.rewrite(`SELECT id, device_id FROM relix_repeating WHERE status = ? AND next_at <= ? ORDER BY next_at`), repeatingActive, now.UnixMilli())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, deviceID string
		if err := rows.Scan(&id, &deviceID); err != nil {
			return err
		}
		due[deviceID] = append(due[deviceID], func() {
			if err := m.runRepeating(ctx, deviceID, id, now); err != nil {
				slog.Warn("a repeating message has to wait", "id", id, "err", err)
			}
		})
	}
	return rows.Err()
}

// runRepeating handles the planned times that have passed. At most the last one is sent.
func (m *Manager) runRepeating(ctx context.Context, deviceID, id string, now time.Time) error {
	for ctx.Err() == nil {
		r, err := m.GetRepeating(ctx, deviceID, id)
		if errors.Is(err, ErrNoRepeating) || err == nil && (r.Status != repeatingActive || r.nextAt > now.UnixMilli()) {
			return nil
		}
		if err != nil {
			return err
		}
		due := time.UnixMilli(r.nextAt)
		if r.LastRun != nil && !r.LastRun.DueAt.Before(due) { // Relix stopped before it could plan the next one
			if _, err := m.advanceRepeating(ctx, r, due); err != nil {
				return err
			}
			continue
		}
		if now.Sub(due) > repeatingMaxLate {
			changed, err := m.advanceRepeating(ctx, r, due)
			if err == nil && changed {
				err = m.noteRun(ctx, deviceID, id, r.nextAt, runSkipped, repeatingTooLate)
			}
			if err != nil {
				return err
			}
			continue
		}
		if !m.isOnline(deviceID) {
			return nil // tried again at the next check
		}
		return m.sendRepeating(ctx, deviceID, r)
	}
	return nil
}

func (m *Manager) sendRepeating(ctx context.Context, deviceID string, r Repeating) error {
	// Taken only while it still is planned like this, so nothing goes out after someone paused it.
	res, err := m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_repeating_runs (repeating_id, device_id, due_at, status)
		SELECT id, device_id, next_at, '`+runSending+`' FROM relix_repeating WHERE id = ? AND status = ? AND next_at = ?`), r.ID, repeatingActive, r.nextAt)
	if err != nil {
		return err
	}
	if taken, err := res.RowsAffected(); err != nil || taken == 0 {
		return err
	}
	retry, reason := m.sendPlanned(ctx, deviceID, r.Phone, r.Message)
	stop := context.WithoutCancel(ctx) // what happened is stored even while Relix stops
	if retry {
		_, err := m.db.ExecContext(stop, m.rewrite(`DELETE FROM relix_repeating_runs WHERE repeating_id = ? AND due_at = ?`), r.ID, r.nextAt)
		return err
	}
	if reason != "" {
		err = m.noteRun(stop, deviceID, r.ID, r.nextAt, runFailed, reason)
	} else {
		r.Sent++
		_, err = m.db.ExecContext(stop, m.rewrite(`UPDATE relix_repeating SET sent = sent + 1 WHERE id = ?`), r.ID)
		err = errors.Join(err, m.noteRun(stop, deviceID, r.ID, r.nextAt, runSent, ""))
	}
	_, planned := m.advanceRepeating(stop, r, time.UnixMilli(r.nextAt))
	return errors.Join(err, planned)
}
