package whatsapp

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/matramdans/relix/internal/version"
)

// How a part of Relix is doing.
const (
	healthOK      = "ok"
	healthWarning = "warning"
	healthError   = "error"
	healthOff     = "off" // not set up, which is fine
)

const (
	lowDisk      = 1 << 30   // bytes; a warning below this
	fullDisk     = 100 << 20 // an error below this
	slowDatabase = time.Second
)

var startedAt = time.Now()

// Health tells how Relix and everything it talks to is doing.
type Health struct {
	Status    string         `json:"status"` // the worst of the parts
	Version   string         `json:"version"`
	StartedAt time.Time      `json:"started_at"`
	Memory    uint64         `json:"memory"`    // bytes
	MemoryOf  string         `json:"memory_of"` // process: all of it, as the system counts; data: without the program itself
	Database  DatabaseHealth `json:"database"`
	Numbers   []NumberHealth `json:"numbers"`
	Outbox    OutboxHealth   `json:"outbox"`
	Webhook   ServiceHealth  `json:"webhook"`
	Chatwoot  ServiceHealth  `json:"chatwoot"`
	N8n       ServiceHealth  `json:"n8n"`
	AI        ServiceHealth  `json:"ai"`
}

type DatabaseHealth struct {
	Status    string  `json:"status"`
	Type      string  `json:"type"` // sqlite or postgres
	LatencyMs float64 `json:"latency_ms"`
	Size      int64   `json:"size,omitempty"`      // bytes
	DiskFree  *uint64 `json:"disk_free,omitempty"` // bytes, for sqlite
	Error     string  `json:"error,omitempty"`
}

type NumberHealth struct {
	ID         string     `json:"id"`
	Label      string     `json:"label,omitempty"`
	Status     string     `json:"status"`
	Connection string     `json:"connection"`       // connected, disconnected, logged_out or banned
	Since      *time.Time `json:"since,omitempty"`  // of the connection
	Reason     string     `json:"reason,omitempty"` // why it isn't connected, if WhatsApp said so
	Drops      int        `json:"drops"`            // times the connection was lost since the server started
}

// OutboxHealth is about messages that wait to be sent.
type OutboxHealth struct {
	Status           string `json:"status"`
	Queued           int    `json:"queued"`
	QueueFailed      int    `json:"queue_failed"`      // added in the last 24 hours and given up
	ScheduledOverdue int    `json:"scheduled_overdue"` // repeating ones too
	ScheduledFailed  int    `json:"scheduled_failed"`  // or skipped because it was too late, in the last 24 hours
	Broadcasts       int    `json:"broadcasts"`        // running
	BroadcastsPaused int    `json:"broadcasts_paused"` // by Relix, because of a problem
}

// ServiceHealth is about something that Relix sends requests to. Counts start with the server.
type ServiceHealth struct {
	Status      string     `json:"status"`
	Done        int        `json:"done"`
	LastDoneAt  *time.Time `json:"last_done_at,omitempty"`
	LastError   string     `json:"last_error,omitempty"` // cleared by the next request that works
	LastErrorAt *time.Time `json:"last_error_at,omitempty"`
}

func (s ServiceHealth) judged(on bool) ServiceHealth {
	switch {
	case !on:
		return ServiceHealth{Status: healthOff}
	case s.LastError != "":
		s.Status = healthWarning
	default:
		s.Status = healthOK
	}
	return s
}

// serviceLog remembers how the requests to one address went.
type serviceLog struct {
	mu      sync.Mutex
	address string
	health  ServiceHealth
}

func (l *serviceLog) note(address string, err error) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.address != address {
		l.address, l.health = address, ServiceHealth{}
	}
	if err == nil {
		l.health.Done++
		l.health.LastDoneAt, l.health.LastError, l.health.LastErrorAt = &now, "", nil
		return
	}
	// The address can hold a secret, and is known anyway.
	if failed := (*url.Error)(nil); errors.As(err, &failed) {
		err = failed.Err
	}
	l.health.LastError, l.health.LastErrorAt = err.Error(), &now
}

// read returns what is known about an address. Anything about an earlier one no longer matters.
func (l *serviceLog) read(address string) ServiceHealth {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.address != address {
		return ServiceHealth{}
	}
	return l.health
}

// connectionLog remembers when the connection of a number changed.
type connectionLog struct {
	mu     sync.Mutex
	status string
	reason string
	since  time.Time
	drops  int
}

func (l *connectionLog) note(status, reason string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.status == "connected" && status != "connected" {
		l.drops++
	}
	// The connection also closes after a ban or logout, which says less than what came before.
	if l.status == status || status == "disconnected" && (l.status == "banned" || l.status == "logged_out") {
		return
	}
	l.status, l.reason, l.since = status, reason, time.Now()
}

func (d *device) health() NumberHealth {
	l := &d.connection
	l.mu.Lock()
	defer l.mu.Unlock()
	n := NumberHealth{ID: d.id, Label: d.label, Drops: l.drops}
	online := d.online()
	if (l.status == "connected") == online && !l.since.IsZero() {
		since := l.since.UTC()
		n.Since = &since
	}
	if online {
		n.Status, n.Connection = healthOK, "connected"
		return n
	}
	n.Status, n.Connection = healthError, "disconnected"
	if l.status != "" && l.status != "connected" {
		n.Connection, n.Reason = l.status, l.reason
	}
	return n
}

// usedMemory returns the memory of the whole process, as in htop. Only Linux tells that without
// help; elsewhere it is what Go holds, which leaves out the program itself.
func usedMemory() (bytes uint64, of string) {
	if data, err := os.ReadFile("/proc/self/statm"); err == nil {
		if fields := strings.Fields(string(data)); len(fields) > 1 {
			if pages, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
				return pages * uint64(os.Getpagesize()), "process"
			}
		}
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	return memory.Sys - memory.HeapReleased, "data"
}

// Ping reports whether the database answers.
func (m *Manager) Ping(ctx context.Context) error {
	var n int
	return m.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM relix_settings`).Scan(&n)
}

func (m *Manager) Health(ctx context.Context) Health {
	memory, memoryOf := usedMemory()
	h := Health{
		Version: version.Version, StartedAt: startedAt.UTC(), Memory: memory, MemoryOf: memoryOf,
		Database: m.databaseHealth(ctx), Numbers: []NumberHealth{},
	}
	in := m.integrations.Load()
	var webhook ServiceHealth
	webhooks := false
	m.mu.RLock()
	for _, d := range m.linked {
		h.Numbers = append(h.Numbers, d.health())
		address := d.webhookURL()
		if address == "" {
			continue
		}
		webhooks = true
		one := d.webhooks.read(address)
		webhook.Done += one.Done
		if later(one.LastDoneAt, webhook.LastDoneAt) {
			webhook.LastDoneAt = one.LastDoneAt
		}
		if later(one.LastErrorAt, webhook.LastErrorAt) {
			webhook.LastErrorAt, webhook.LastError = one.LastErrorAt, one.LastError
		}
	}
	m.mu.RUnlock()
	slices.SortFunc(h.Numbers, func(a, b NumberHealth) int { return cmp.Compare(a.ID, b.ID) })
	h.Webhook = webhook.judged(webhooks)

	if h.Database.Status != healthError {
		h.Outbox = m.outboxHealth(ctx)
	} else {
		h.Outbox.Status = healthError
	}
	c := m.ChatwootStatus()
	h.Chatwoot = ServiceHealth{Done: c.Copied + c.Replies, LastError: c.LastError, LastErrorAt: c.LastErrorAt}.judged(in != nil && in.chatwoot != nil)
	if in != nil {
		h.N8n = in.n8nLog.read("n8n").judged(in.n8n != nil)
	} else {
		h.N8n.Status = healthOff
	}
	a := m.AIStatus()
	h.AI = ServiceHealth{Done: a.Replies, LastDoneAt: a.LastReplyAt, LastError: a.LastError, LastErrorAt: a.LastErrorAt}.judged(m.AISettings().Enabled)

	parts := []string{h.Database.Status, h.Outbox.Status, h.Webhook.Status, h.Chatwoot.Status, h.N8n.Status, h.AI.Status}
	for _, n := range h.Numbers {
		parts = append(parts, n.Status)
	}
	h.Status = healthOK
	if slices.Contains(parts, healthError) {
		h.Status = healthError
	} else if slices.Contains(parts, healthWarning) {
		h.Status = healthWarning
	}
	return h
}

func later(a, b *time.Time) bool { return a != nil && (b == nil || a.After(*b)) }

func (m *Manager) databaseHealth(ctx context.Context) DatabaseHealth {
	h := DatabaseHealth{Status: healthOK, Type: "sqlite"}
	if m.dbDriver == "pgx" {
		h.Type = "postgres"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	start := time.Now()
	err := m.Ping(ctx)
	took := time.Since(start)
	h.LatencyMs = float64(took.Microseconds()) / 1000
	if err != nil {
		h.Status, h.Error = healthError, err.Error()
		return h
	}
	if took > slowDatabase {
		h.Status = healthWarning
	}
	if h.Type == "postgres" {
		m.db.QueryRowContext(ctx, `SELECT pg_database_size(current_database())`).Scan(&h.Size) // left out when not allowed
		return h
	}
	for _, suffix := range []string{"", "-wal"} {
		if info, err := os.Stat(m.dbFile + suffix); err == nil {
			h.Size += info.Size()
		}
	}
	if free, ok := freeSpace(filepath.Dir(m.dbFile)); ok {
		h.DiskFree = &free
		if free < fullDisk {
			h.Status = healthError
		} else if free < lowDisk {
			h.Status = healthWarning
		}
	}
	return h
}

// databaseFile is where SQLite keeps the database, from the connection string.
func databaseFile(dsn string) string {
	path, _, _ := strings.Cut(strings.TrimPrefix(dsn, "file:"), "?")
	return path
}

func (m *Manager) outboxHealth(ctx context.Context) OutboxHealth {
	h := OutboxHealth{Status: healthOK}
	now := time.Now().UTC()
	var repeatingOverdue, repeatingMissed int
	day, late := now.Add(-24*time.Hour), now.Add(-2*time.Minute)
	for _, count := range []struct {
		into  *int
		query string
		args  []any
	}{
		{&h.Queued, `SELECT COUNT(*) FROM relix_message_queue WHERE status = 'pending'`, nil},
		{&h.QueueFailed, `SELECT COUNT(*) FROM relix_message_queue WHERE status = 'failed' AND created_at >= ?`, []any{day}},
		{&h.ScheduledOverdue, `SELECT COUNT(*) FROM relix_scheduled_messages WHERE status = 'pending' AND scheduled_at <= ?`, []any{late}},
		{&repeatingOverdue, `SELECT COUNT(*) FROM relix_repeating WHERE status = ? AND next_at <= ?`, []any{repeatingActive, late.UnixMilli()}},
		{&h.ScheduledFailed, `SELECT COUNT(*) FROM relix_scheduled_messages WHERE status = 'failed' AND sent_at >= ?`, []any{day}},
		{&repeatingMissed, `SELECT COUNT(*) FROM relix_repeating_runs WHERE done_at >= ? AND (status = ? OR status = ? AND error <> ?)`, []any{day.UnixMilli(), runFailed, runSkipped, repeatingSkippedBy}},
		{&h.Broadcasts, `SELECT COUNT(*) FROM relix_broadcasts WHERE status = 'running'`, nil},
		{&h.BroadcastsPaused, `SELECT COUNT(*) FROM relix_broadcasts WHERE status = 'paused' AND problem <> ''`, nil},
	} {
		if err := m.db.QueryRowContext(ctx, m.rewrite(count.query), count.args...).Scan(count.into); err != nil {
			h.Status = healthError
			return h
		}
	}
	h.ScheduledOverdue += repeatingOverdue
	h.ScheduledFailed += repeatingMissed
	if h.QueueFailed+h.ScheduledFailed+h.ScheduledOverdue+h.BroadcastsPaused > 0 {
		h.Status = healthWarning
	}
	return h
}
