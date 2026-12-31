package whatsapp

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

const (
	broadcastCheck       = 10 * time.Second // how often to look whether a number is back online
	broadcastMaxWait     = time.Minute      // the longest nap, in case the clock changes
	broadcastRetry       = time.Minute      // after WhatsApp didn't answer
	broadcastMaxFailures = 5                // in a row, before a broadcast is paused
	broadcastUploadAge   = 12 * time.Hour   // how long an uploaded file is used again
)

// What the report says about messages that weren't sent.
const (
	notOnWhatsApp        = "This number isn't on WhatsApp."
	stoppedWhileSending  = "Relix stopped while sending this, so it may or may not have arrived."
	noConfirmation       = "WhatsApp didn't confirm this message, so it may or may not have arrived."
	pausedAfterFailures  = "Paused because 5 messages in a row failed. Check the number on the phone before you resume."
	pausedWithoutAnswers = "Paused because WhatsApp kept refusing to look up numbers or take the file."
)

type broadcastState struct {
	waiting string
	until   time.Time
}

type broadcastUpload struct {
	resp whatsmeow.UploadResponse
	at   time.Time
}

// broadcasts keeps track of what is running. Everything that has to survive a restart is in the database.
type broadcasts struct {
	ctx      context.Context
	mu       sync.Mutex
	runners  map[string]chan struct{} // device -> wakes its runner
	states   map[string]broadcastState
	failures map[string]int // in a row, by broadcast
	uploads  map[string]broadcastUpload
	early    map[string]map[string]string // device -> receipts that came while a message was being sent
}

func (b *broadcasts) state(id string) (string, *time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, ok := b.states[id]
	if !ok || s.until.IsZero() {
		return s.waiting, nil
	}
	until := s.until.UTC()
	return s.waiting, &until
}

func (b *broadcasts) setState(id, waiting string, until time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.states[id] = broadcastState{waiting, until}
}

func (b *broadcasts) forget(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.states, id)
	delete(b.failures, id)
	delete(b.uploads, id)
}

// failed counts a failure and reports whether there were too many in a row.
func (b *broadcasts) failed(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures[id]++
	return b.failures[id] >= broadcastMaxFailures
}

func (b *broadcasts) succeeded(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.failures, id)
}

// resumeBroadcasts continues what was running when Relix stopped.
func (m *Manager) resumeBroadcasts(ctx context.Context) error {
	// Sending these again could reach people twice.
	if _, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_broadcast_recipients SET status = ?, error = ? WHERE status = ?`),
		recipientFailed, stoppedWhileSending, recipientSending); err != nil {
		return err
	}
	rows, err := m.db.QueryContext(ctx, m.rewrite(`SELECT DISTINCT device_id FROM relix_broadcasts WHERE status = ?`), broadcastRunning)
	if err != nil {
		return err
	}
	defer rows.Close()
	var devices []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		devices = append(devices, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, id := range devices {
		m.runBroadcasts(id)
	}
	return nil
}

// runBroadcasts makes sure the broadcasts of a number are running. Each number has one runner,
// so its messages never go out at the same time.
func (m *Manager) runBroadcasts(deviceID string) {
	b := &m.broadcasts
	b.mu.Lock()
	defer b.mu.Unlock()
	if wake, ok := b.runners[deviceID]; ok {
		select {
		case wake <- struct{}{}:
		default:
		}
		return
	}
	wake := make(chan struct{}, 1)
	b.runners[deviceID] = wake
	go m.broadcastRunner(b.ctx, deviceID, wake)
}

func (m *Manager) broadcastRunner(ctx context.Context, deviceID string, wake chan struct{}) {
	b := &m.broadcasts
	for ctx.Err() == nil {
		pause, idle, err := m.broadcastStep(ctx, deviceID)
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("a broadcast can't continue for now", "device", deviceID, "err", err)
			}
			pause, idle = broadcastRetry, true
		}
		if pause == 0 && idle { // nothing left, unless something was started just now
			b.mu.Lock()
			if len(wake) == 0 {
				delete(b.runners, deviceID)
				b.mu.Unlock()
				return
			}
			b.mu.Unlock()
		}
		interrupt := wake
		if !idle { // the pause between messages always runs its course
			interrupt = nil
		}
		timer := time.NewTimer(pause)
		select {
		case <-ctx.Done():
		case <-interrupt:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// broadcastStep sends at most one message. It returns how long to wait before the next step, and
// whether that is only to look again (idle) rather than the pause after a message.
// Idle without a pause means that no broadcast is running.
func (m *Manager) broadcastStep(ctx context.Context, deviceID string) (pause time.Duration, idle bool, err error) {
	list, err := m.runningBroadcasts(ctx, deviceID)
	if err != nil || len(list) == 0 {
		return 0, true, err
	}
	now := time.Now()
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok || !d.online() {
		for _, b := range list {
			m.broadcasts.setState(b.ID, "offline", time.Time{})
		}
		return broadcastCheck, true, nil
	}

	pause = broadcastMaxWait
	for i, b := range list {
		waiting, until := "hours", b.Settings.opensAt(now)
		if !until.After(now) && b.Settings.DailyLimit > 0 {
			start, end := b.Settings.today(now)
			sent := 0
			if err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT COUNT(*) FROM relix_broadcast_recipients WHERE device_id = ? AND sent_at >= ?`), deviceID, start.UnixMilli()).Scan(&sent); err != nil {
				return 0, true, err
			}
			if sent >= b.Settings.DailyLimit {
				waiting, until = "daily_limit", end
			}
		}
		if until.After(now) {
			m.broadcasts.setState(b.ID, waiting, until)
			pause = min(pause, until.Sub(now))
			continue
		}
		for _, later := range list[i+1:] {
			m.broadcasts.setState(later.ID, "queue", time.Time{})
		}
		return m.sendNext(ctx, d, b)
	}
	return pause, true, nil
}

// runningBroadcasts lists them without counting recipients, the oldest first.
func (m *Manager) runningBroadcasts(ctx context.Context, deviceID string) ([]Broadcast, error) {
	rows, err := m.db.QueryContext(ctx, m.rewrite(`SELECT id, data FROM relix_broadcasts WHERE device_id = ? AND status = ? ORDER BY created_at, id`), deviceID, broadcastRunning)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Broadcast
	for rows.Next() {
		var b Broadcast
		var data string
		if err := rows.Scan(&b.ID, &data); err != nil {
			return nil, err
		}
		if err := m.openJSON(data, &b.broadcastData, b.ID, "broadcast"); err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

// sendNext sends the next message of a broadcast, or finishes it when there is none.
func (m *Manager) sendNext(ctx context.Context, d *device, b Broadcast) (pause time.Duration, idle bool, err error) {
	var position int
	var phone, sealed string
	err = m.db.QueryRowContext(ctx, m.rewrite(`SELECT position, phone, recipient_values FROM relix_broadcast_recipients WHERE broadcast_id = ? AND status = ? ORDER BY position LIMIT 1`),
		b.ID, recipientPending).Scan(&position, &phone, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_broadcasts SET status = ?, file = NULL, finished_at = ? WHERE id = ? AND status = ?`),
			broadcastFinished, time.Now().UnixMilli(), b.ID, broadcastRunning)
		m.broadcasts.forget(b.ID)
		return 0, false, err
	}
	if err != nil {
		return 0, true, err
	}
	values, err := m.openValues(b.ID, position, sealed)
	if err != nil {
		return 0, true, err
	}
	text, _ := fillIn(b.Message, values)

	// Nothing has been sent yet, so when WhatsApp doesn't answer here, this can be repeated.
	later := func(err error) (time.Duration, bool, error) {
		if !d.online() || ctx.Err() != nil {
			return broadcastCheck, true, nil
		}
		slog.Warn("a broadcast has to wait", "device", d.id, "err", err)
		if m.broadcasts.failed(b.ID) {
			return 0, false, m.pauseBroadcast(ctx, b.ID, pausedWithoutAnswers)
		}
		m.broadcasts.setState(b.ID, "error", time.Now().Add(broadcastRetry))
		return broadcastRetry, true, nil
	}
	to := parseJID(phone)
	if to.Server == types.DefaultUserServer {
		found, err := d.findOnWhatsApp(ctx, []string{"+" + to.User})
		if err != nil {
			return later(err)
		}
		if len(found) == 0 || !found[0].IsIn {
			// Looking up many unknown numbers in a row stands out too, so this pauses as well.
			return m.broadcastPause(b), false, m.recordBroadcast(ctx, b.ID, position, recipientSkipped, notOnWhatsApp)
		}
		if number := found[0].PhoneNumber; number.Server == types.DefaultUserServer {
			to = number.ToNonAD() // some countries have numbers that can be written in two ways
		}
	}
	var msg *waE2E.Message
	if b.FileType == "" {
		msg = m.textWithPreview(ctx, text)
	} else {
		up, err := m.uploadBroadcast(ctx, d, b)
		if err != nil {
			return later(err)
		}
		msg = broadcastMessage(b.broadcastData, text, up)
	}

	// Taken only while it still runs, so nothing goes out after someone pressed pause.
	res, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_broadcast_recipients SET status = ? WHERE broadcast_id = ? AND position = ? AND status = ?
		AND EXISTS (SELECT 1 FROM relix_broadcasts WHERE id = ? AND status = ?)`), recipientSending, b.ID, position, recipientPending, b.ID, broadcastRunning)
	if err != nil {
		return 0, true, err
	}
	if taken, err := res.RowsAffected(); err != nil || taken == 0 {
		return 0, false, err
	}
	m.broadcasts.mu.Lock()
	m.broadcasts.early[d.id] = map[string]string{}
	m.broadcasts.mu.Unlock()
	sending, cancel := context.WithTimeout(ctx, 2*time.Minute)
	resp, sendErr := d.send(sending, to, msg)
	cancel()

	stop := context.WithoutCancel(ctx) // what happened is stored even while Relix stops
	pause = m.broadcastPause(b)
	switch {
	case sendErr == nil:
		m.broadcasts.succeeded(b.ID)
		_, err = m.db.ExecContext(stop, m.rewrite(`UPDATE relix_broadcast_recipients SET status = ?, message_id = ?, sent_at = ? WHERE broadcast_id = ? AND position = ?`),
			recipientSent, resp.ID, time.Now().UnixMilli(), b.ID, position)
	case errors.Is(sendErr, whatsmeow.ErrNotConnected) || errors.Is(sendErr, whatsmeow.ErrNotLoggedIn):
		err = m.recordBroadcast(stop, b.ID, position, recipientPending, "")
		pause = max(pause, broadcastCheck)
	default:
		reason := sendErr.Error()
		if errors.Is(sendErr, whatsmeow.ErrMessageTimedOut) || errors.Is(sendErr, context.DeadlineExceeded) || errors.Is(sendErr, context.Canceled) {
			reason = noConfirmation
		}
		err = m.recordBroadcast(stop, b.ID, position, recipientFailed, reason)
		if m.broadcasts.failed(b.ID) {
			err = errors.Join(err, m.pauseBroadcast(stop, b.ID, pausedAfterFailures))
		}
	}
	m.broadcasts.mu.Lock()
	early := m.broadcasts.early[d.id]
	delete(m.broadcasts.early, d.id)
	m.broadcasts.mu.Unlock()
	if status := early[resp.ID]; status != "" {
		m.applyReceipt(stop, d.id, resp.ID, status)
	}
	return pause, false, err
}

// broadcastPause picks the pause before the next message.
func (m *Manager) broadcastPause(b Broadcast) time.Duration {
	shortest, longest := time.Duration(b.Settings.MinDelay)*time.Second, time.Duration(b.Settings.MaxDelay)*time.Second
	pause := shortest + rand.N(longest-shortest+1)
	m.broadcasts.setState(b.ID, "", time.Now().Add(pause))
	return pause
}

func (m *Manager) recordBroadcast(ctx context.Context, id string, position int, status, reason string) error {
	_, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_broadcast_recipients SET status = ?, error = ? WHERE broadcast_id = ? AND position = ?`), status, reason, id, position)
	return err
}

func (m *Manager) pauseBroadcast(ctx context.Context, id, problem string) error {
	m.broadcasts.forget(id)
	_, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_broadcasts SET status = ?, problem = ? WHERE id = ? AND status = ?`), broadcastPaused, problem, id, broadcastRunning)
	return err
}

// uploadBroadcast uploads the file once for many recipients.
func (m *Manager) uploadBroadcast(ctx context.Context, d *device, b Broadcast) (*whatsmeow.UploadResponse, error) {
	m.broadcasts.mu.Lock()
	known, ok := m.broadcasts.uploads[b.ID]
	m.broadcasts.mu.Unlock()
	if ok && time.Since(known.at) < broadcastUploadAge {
		return &known.resp, nil
	}
	data, err := m.broadcastFile(ctx, b.ID)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("the file is gone")
	}
	resp, err := d.upload(ctx, data, broadcastKind(b.FileType))
	if err != nil {
		return nil, err
	}
	m.broadcasts.mu.Lock()
	m.broadcasts.uploads[b.ID] = broadcastUpload{resp, time.Now()}
	m.broadcasts.mu.Unlock()
	return &resp, nil
}

// receiptToBroadcast notes that messages of a broadcast arrived or were read. In groups that
// would need everyone's receipts, so it is left out there.
func (d *device) receiptToBroadcast(v *events.Receipt) {
	status := ""
	switch v.Type {
	case types.ReceiptTypeDelivered:
		status = recipientDelivered
	case types.ReceiptTypeRead, types.ReceiptTypePlayed:
		status = recipientRead
	}
	if status == "" || v.IsFromMe || v.IsGroup || d.mgr == nil {
		return
	}
	for _, id := range v.MessageIDs {
		// The message may be so fresh that its ID isn't stored yet.
		d.mgr.broadcasts.mu.Lock()
		if early, sending := d.mgr.broadcasts.early[d.id]; sending && early[id] != recipientRead {
			early[id] = status
		}
		d.mgr.broadcasts.mu.Unlock()
		d.mgr.applyReceipt(context.Background(), d.id, id, status)
	}
}

func (m *Manager) applyReceipt(ctx context.Context, deviceID, messageID, status string) {
	before := recipientSent // what was read doesn't go back to delivered
	if status == recipientRead {
		before = recipientDelivered
	}
	if _, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_broadcast_recipients SET status = ? WHERE device_id = ? AND message_id = ? AND status IN (?, ?)`),
		status, deviceID, messageID, recipientSent, before); err != nil {
		slog.Warn("failed to note a receipt for a broadcast", "err", err)
	}
}
