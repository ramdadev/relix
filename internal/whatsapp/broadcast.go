package whatsapp

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // sending hours work on systems without time zones

	"github.com/google/uuid"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

const (
	MaxBroadcastRecipients = 10_000
	MaxBroadcastFile       = maxMediaBytes
	maxBroadcastMessage    = 60_000 // characters; WhatsApp refuses messages over 65,536
)

// What can happen to a broadcast and to each of its messages.
const (
	broadcastRunning   = "running"
	broadcastPaused    = "paused"
	broadcastFinished  = "finished"
	broadcastCancelled = "cancelled"

	recipientPending   = "pending"
	recipientSending   = "sending" // only while a message is on its way to WhatsApp
	recipientSent      = "sent"
	recipientDelivered = "delivered"
	recipientRead      = "read"
	recipientFailed    = "failed"
	recipientSkipped   = "skipped"
)

// RecipientStatuses are the statuses a recipient can be filtered by.
var RecipientStatuses = []string{recipientPending, recipientSent, recipientDelivered, recipientRead, recipientFailed, recipientSkipped}

var (
	ErrNoBroadcast = errors.New("broadcast not found")
	// ErrBroadcastState is returned for a change that no longer makes sense.
	ErrBroadcastState = errors.New("the broadcast has already ended")
	ErrBroadcastBusy  = errors.New("cancel the broadcast before you delete it")
)

// InvalidBroadcast says what is wrong with a new broadcast.
type InvalidBroadcast string

func (e InvalidBroadcast) Error() string { return string(e) }

// BroadcastRecipient is someone to write to, with the values for the tags in the message.
type BroadcastRecipient struct {
	Phone  string            `json:"phone"`
	Values map[string]string `json:"values,omitempty"`
}

// BroadcastSettings decide how fast and when messages go out.
type BroadcastSettings struct {
	MinDelay   int    `json:"min_delay"`   // seconds between messages, at random between these two
	MaxDelay   int    `json:"max_delay"`   //
	DailyLimit int    `json:"daily_limit"` // for all broadcasts of the number together; 0 = no limit
	SendFrom   string `json:"send_from"`   // 08:00; both empty = at any time
	SendUntil  string `json:"send_until"`
	TimeZone   string `json:"time_zone"` // such as Asia/Jakarta; empty = the server's
}

// DefaultBroadcastSettings are careful ones, for whoever doesn't choose.
var DefaultBroadcastSettings = BroadcastSettings{MinDelay: 5, MaxDelay: 15, DailyLimit: 200}

// NewBroadcast is a broadcast to start.
type NewBroadcast struct {
	Name       string
	Message    string
	Recipients []BroadcastRecipient
	Settings   BroadcastSettings
	File       []byte // optional
	FileName   string
}

// broadcastData is the part of a broadcast that is encrypted.
type broadcastData struct {
	Name     string            `json:"name"`
	Message  string            `json:"message"`
	FileName string            `json:"file_name,omitempty"`
	FileType string            `json:"file_type,omitempty"`
	Settings BroadcastSettings `json:"settings"`
}

type Broadcast struct {
	ID string `json:"id"`
	broadcastData
	Status     string         `json:"status"`            // running, paused, finished or cancelled
	Problem    string         `json:"problem,omitempty"` // why Relix paused it
	Waiting    string         `json:"waiting,omitempty"` // why a running one doesn't send now: offline, hours, daily_limit, queue or error
	NextAt     *time.Time     `json:"next_at,omitempty"` // when it tries again
	Total      int            `json:"total"`
	Counts     map[string]int `json:"counts"` // recipients by status
	CreatedAt  time.Time      `json:"created_at"`
	FinishedAt *time.Time     `json:"finished_at,omitempty"`
}

// BroadcastResult is what happened to one message.
type BroadcastResult struct {
	Position  int               `json:"position"`
	Phone     string            `json:"phone"`
	Values    map[string]string `json:"values,omitempty"`
	Status    string            `json:"status"`
	Error     string            `json:"error,omitempty"`
	MessageID string            `json:"message_id,omitempty"`
	SentAt    *time.Time        `json:"sent_at,omitempty"`
}

func (m *Manager) initBroadcasts(ctx context.Context) error {
	blob := "BLOB"
	if m.dbDriver == "pgx" {
		blob = "BYTEA"
	}
	m.broadcasts.ctx = ctx
	m.broadcasts.runners = map[string]chan struct{}{}
	m.broadcasts.states = map[string]broadcastState{}
	m.broadcasts.failures = map[string]int{}
	m.broadcasts.uploads = map[string]broadcastUpload{}
	m.broadcasts.early = map[string]map[string]string{}
	for _, query := range []string{
		`CREATE TABLE IF NOT EXISTS relix_broadcasts (
			id          TEXT PRIMARY KEY,
			device_id   TEXT NOT NULL,
			status      TEXT NOT NULL,
			problem     TEXT NOT NULL DEFAULT '',
			data        TEXT NOT NULL,
			file        ` + blob + `,
			created_at  BIGINT NOT NULL,
			finished_at BIGINT NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS relix_broadcast_recipients (
			broadcast_id TEXT NOT NULL,
			position     INTEGER NOT NULL,
			device_id    TEXT NOT NULL,
			phone        TEXT NOT NULL,
			recipient_values TEXT NOT NULL,
			status       TEXT NOT NULL,
			error        TEXT NOT NULL DEFAULT '',
			message_id   TEXT NOT NULL DEFAULT '',
			sent_at      BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (broadcast_id, position)
		)`,
		`CREATE INDEX IF NOT EXISTS relix_broadcast_messages ON relix_broadcast_recipients (device_id, message_id)`,
		`CREATE INDEX IF NOT EXISTS relix_broadcast_sent ON relix_broadcast_recipients (device_id, sent_at)`,
	} {
		if _, err := m.db.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	return nil
}

var broadcastTag = regexp.MustCompile(`\{([^{}\n]+)\}`)

func tagName(tag string) string { return strings.ToLower(strings.TrimSpace(tag)) }

// fillIn replaces tags such as {name}. missing is the first one without a value.
func fillIn(message string, values map[string]string) (text, missing string) {
	byName := make(map[string]string, len(values))
	for name, value := range values {
		byName[tagName(name)] = value
	}
	text = broadcastTag.ReplaceAllStringFunc(message, func(tag string) string {
		value, ok := byName[tagName(tag[1:len(tag)-1])]
		if !ok && missing == "" {
			missing = tag
		}
		return value
	})
	return text, missing
}

var phoneSeparators = strings.NewReplacer(" ", "", "(", "", ")", "", "+", "", ".", "", "-", "", "\u00a0", "")

// recipientAddress cleans up a phone number, and says what is wrong with it.
func recipientAddress(phone string) (string, error) {
	phone = strings.TrimSpace(phone)
	if user, server, ok := strings.Cut(phone, "@"); ok {
		if user != "" && slices.Contains([]string{types.GroupServer, types.DefaultUserServer, types.HiddenUserServer}, server) {
			return phone, nil
		}
		return "", fmt.Errorf("%q isn't a phone number", phone)
	}
	digits := phoneSeparators.Replace(phone)
	if _, err := strconv.ParseUint(digits, 10, 64); err != nil || len(digits) < 7 || len(digits) > 15 {
		return "", fmt.Errorf("%q isn't a phone number", phone)
	}
	if digits[0] == '0' {
		return "", fmt.Errorf("%q needs its country code instead of the 0", phone)
	}
	return digits, nil
}

func clockMinutes(clock string) (int, error) {
	t, err := time.Parse("15:04", clock)
	return t.Hour()*60 + t.Minute(), err
}

func (s BroadcastSettings) location() (*time.Location, error) {
	if s.TimeZone == "" {
		return time.Local, nil
	}
	return time.LoadLocation(s.TimeZone)
}

func (s BroadcastSettings) check() error {
	if s.MinDelay < 1 || s.MaxDelay < s.MinDelay || s.MaxDelay > 3600 {
		return InvalidBroadcast("the pause between messages must be 1 to 3600 seconds, the shortest one first")
	}
	if s.DailyLimit < 0 {
		return InvalidBroadcast("daily_limit can't be negative")
	}
	if _, err := s.location(); err != nil {
		return InvalidBroadcast("time_zone must be a name such as Asia/Jakarta")
	}
	if s.SendFrom == "" && s.SendUntil == "" {
		return nil
	}
	_, err := clockMinutes(s.SendFrom)
	if _, err2 := clockMinutes(s.SendUntil); err != nil || err2 != nil || s.SendFrom == s.SendUntil {
		return InvalidBroadcast("send_from and send_until must be two different times such as 08:00 and 20:00")
	}
	return nil
}

// opensAt returns when messages may go out: now, or the next time sending hours begin.
// Hours can run past midnight, such as 20:00 to 02:00.
func (s BroadcastSettings) opensAt(now time.Time) time.Time {
	if s.SendFrom == "" {
		return now
	}
	loc, err := s.location()
	if err != nil {
		loc = time.Local
	}
	local := now.In(loc)
	from, _ := clockMinutes(s.SendFrom)
	until, _ := clockMinutes(s.SendUntil)
	minute := local.Hour()*60 + local.Minute()
	if from < until && minute >= from && minute < until || from > until && (minute >= from || minute < until) {
		return now
	}
	day := local.Day()
	if minute >= from {
		day++
	}
	return time.Date(local.Year(), local.Month(), day, from/60, from%60, 0, 0, loc)
}

// today returns when the current day began and when it ends.
func (s BroadcastSettings) today(now time.Time) (start, end time.Time) {
	loc, err := s.location()
	if err != nil {
		loc = time.Local
	}
	y, mo, d := now.In(loc).Date()
	return time.Date(y, mo, d, 0, 0, 0, 0, loc), time.Date(y, mo, d+1, 0, 0, 0, 0, loc)
}

// StartBroadcast checks and stores a broadcast, which then runs in the background.
func (m *Manager) StartBroadcast(ctx context.Context, deviceID string, b NewBroadcast) (Broadcast, error) {
	b.Name, b.Message = strings.TrimSpace(b.Name), strings.TrimSpace(b.Message)
	m.mu.RLock()
	_, linked := m.linked[deviceID]
	m.mu.RUnlock()
	switch {
	case !linked:
		return Broadcast{}, InvalidBroadcast("link this number to WhatsApp first")
	case b.Message == "" && len(b.File) == 0:
		return Broadcast{}, InvalidBroadcast("a message or a file is required")
	case len(b.Recipients) == 0:
		return Broadcast{}, InvalidBroadcast("recipients required")
	case len(b.Recipients) > MaxBroadcastRecipients:
		return Broadcast{}, InvalidBroadcast(fmt.Sprintf("a broadcast can have at most %d recipients", MaxBroadcastRecipients))
	case len(b.File) > MaxBroadcastFile:
		return Broadcast{}, InvalidBroadcast("the file can be at most 50 MB")
	}
	if err := b.Settings.check(); err != nil {
		return Broadcast{}, err
	}
	recipients := slices.Clone(b.Recipients)
	for i := range recipients {
		r := &recipients[i]
		phone, err := recipientAddress(r.Phone)
		if err != nil {
			return Broadcast{}, InvalidBroadcast(fmt.Sprintf("recipient %d: %v", i+1, err))
		}
		r.Phone = phone
		text, missing := fillIn(b.Message, r.Values)
		if missing != "" {
			return Broadcast{}, InvalidBroadcast(fmt.Sprintf("recipient %d has no value for %s", i+1, missing))
		}
		if len([]rune(text)) > maxBroadcastMessage {
			return Broadcast{}, InvalidBroadcast(fmt.Sprintf("the message for recipient %d is too long", i+1))
		}
		if strings.TrimSpace(text) == "" && len(b.File) == 0 {
			return Broadcast{}, InvalidBroadcast(fmt.Sprintf("the message for recipient %d is empty", i+1))
		}
	}

	id, now := uuid.New().String(), time.Now()
	data := broadcastData{Name: b.Name, Message: b.Message, Settings: b.Settings}
	if len(b.File) > 0 {
		data.FileName, data.FileType = b.FileName, http.DetectContentType(b.File)
		if data.FileName == "" {
			data.FileName = "file"
		}
		// The name tells documents apart that look alike, such as Word and ZIP files.
		if byName := mime.TypeByExtension(filepath.Ext(data.FileName)); byName != "" &&
			broadcastKind(data.FileType) == whatsmeow.MediaDocument && broadcastKind(byName) == whatsmeow.MediaDocument {
			data.FileType = byName
		}
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return Broadcast{}, err
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Broadcast{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, m.rewrite(`INSERT INTO relix_broadcasts (id, device_id, status, data, file, created_at) VALUES (?, ?, ?, ?, ?, ?)`),
		id, deviceID, broadcastRunning, m.vault.seal(string(encoded), id, "broadcast"), m.vault.sealBytes(b.File, id, "file"), now.UnixMilli()); err != nil {
		return Broadcast{}, err
	}
	position := 0
	for chunk := range slices.Chunk(recipients, 200) {
		args := make([]any, 0, len(chunk)*6)
		for _, r := range chunk {
			values := ""
			if len(r.Values) > 0 {
				encoded, err := json.Marshal(r.Values)
				if err != nil {
					return Broadcast{}, err
				}
				values = m.vault.seal(string(encoded), id, strconv.Itoa(position), "values")
			}
			args = append(args, id, position, deviceID, r.Phone, values, recipientPending)
			position++
		}
		query := `INSERT INTO relix_broadcast_recipients (broadcast_id, position, device_id, phone, recipient_values, status) VALUES (?, ?, ?, ?, ?, ?)` +
			strings.Repeat(`, (?, ?, ?, ?, ?, ?)`, len(chunk)-1)
		if _, err := tx.ExecContext(ctx, m.rewrite(query), args...); err != nil {
			return Broadcast{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Broadcast{}, err
	}
	m.runBroadcasts(deviceID)
	return m.Broadcast(ctx, deviceID, id)
}

// Broadcasts lists the broadcasts of a number, the newest first.
func (m *Manager) Broadcasts(ctx context.Context, deviceID string) ([]Broadcast, error) {
	return m.queryBroadcasts(ctx, `device_id = ? ORDER BY created_at DESC, id`, deviceID)
}

func (m *Manager) Broadcast(ctx context.Context, deviceID, id string) (Broadcast, error) {
	list, err := m.queryBroadcasts(ctx, `device_id = ? AND id = ?`, deviceID, id)
	if err == nil && len(list) == 0 {
		err = ErrNoBroadcast
	}
	if err != nil {
		return Broadcast{}, err
	}
	return list[0], nil
}

func (m *Manager) queryBroadcasts(ctx context.Context, condition string, args ...any) ([]Broadcast, error) {
	rows, err := m.db.QueryContext(ctx, m.rewrite(`SELECT id, status, problem, data, created_at, finished_at FROM relix_broadcasts WHERE `+condition), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Broadcast{}
	for rows.Next() {
		b := Broadcast{Counts: map[string]int{}}
		for _, status := range RecipientStatuses {
			b.Counts[status] = 0
		}
		var data string
		var created, finished int64
		if err := rows.Scan(&b.ID, &b.Status, &b.Problem, &data, &created, &finished); err != nil {
			return nil, err
		}
		if err := m.openJSON(data, &b.broadcastData, b.ID, "broadcast"); err != nil {
			return nil, err
		}
		b.CreatedAt, b.FinishedAt = time.UnixMilli(created).UTC(), optionalTime(finished)
		list = append(list, b)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for i := range list {
		if err := m.countRecipients(ctx, &list[i]); err != nil {
			return nil, err
		}
		if list[i].Status == broadcastRunning {
			list[i].Waiting, list[i].NextAt = m.broadcasts.state(list[i].ID)
		}
	}
	return list, nil
}

func (m *Manager) countRecipients(ctx context.Context, b *Broadcast) error {
	rows, err := m.db.QueryContext(ctx, m.rewrite(`SELECT status, COUNT(*) FROM relix_broadcast_recipients WHERE broadcast_id = ? GROUP BY status`), b.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return err
		}
		if status == recipientSending {
			status = recipientPending
		}
		b.Counts[status] += count
		b.Total += count
	}
	return rows.Err()
}

func optionalTime(ms int64) *time.Time {
	if ms == 0 {
		return nil
	}
	t := time.UnixMilli(ms).UTC()
	return &t
}

// BroadcastResults lists what happened to each message, in the order of the recipients.
// status is one of RecipientStatuses, or empty for all; a limit of 0 returns everything.
func (m *Manager) BroadcastResults(ctx context.Context, deviceID, id, status string, limit, offset int) ([]BroadcastResult, error) {
	query := `SELECT position, phone, recipient_values, status, error, message_id, sent_at FROM relix_broadcast_recipients WHERE broadcast_id = ? AND device_id = ?`
	args := []any{id, deviceID}
	switch status {
	case "":
	case recipientPending:
		query += ` AND status IN (?, ?)`
		args = append(args, recipientPending, recipientSending)
	default:
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY position`
	if limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)
	}
	rows, err := m.db.QueryContext(ctx, m.rewrite(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []BroadcastResult{}
	for rows.Next() {
		var r BroadcastResult
		var values string
		var sent int64
		if err := rows.Scan(&r.Position, &r.Phone, &values, &r.Status, &r.Error, &r.MessageID, &sent); err != nil {
			return nil, err
		}
		if r.Values, err = m.openValues(id, r.Position, values); err != nil {
			return nil, err
		}
		if r.Status == recipientSending {
			r.Status = recipientPending
		}
		r.SentAt = optionalTime(sent)
		r.Position++ // people count from 1
		list = append(list, r)
	}
	return list, rows.Err()
}

// openJSON reads encrypted JSON. Nothing stored leaves the target as it is.
func (m *Manager) openJSON(sealed string, target any, place ...string) error {
	text, err := m.vault.open(sealed, place...)
	if err != nil || text == "" {
		return err
	}
	return json.Unmarshal([]byte(text), target)
}

func (m *Manager) openValues(id string, position int, sealed string) (values map[string]string, err error) {
	err = m.openJSON(sealed, &values, id, strconv.Itoa(position), "values")
	return values, err
}

// WriteBroadcastReport writes what happened to each message as CSV, which Excel can open.
func (m *Manager) WriteBroadcastReport(ctx context.Context, w io.Writer, deviceID, id string) error {
	results, err := m.BroadcastResults(ctx, deviceID, id, "", 0, 0)
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for _, r := range results {
		for name := range r.Values {
			names[name] = true
		}
	}
	columns := make([]string, 0, len(names))
	for name := range names {
		columns = append(columns, name)
	}
	slices.Sort(columns)
	io.WriteString(w, "\ufeff") // tells Excel that it is UTF-8
	out := csv.NewWriter(w)
	header := []string{"phone", "status", "sent_at", "error"}
	for _, column := range columns {
		header = append(header, plainCell(column))
	}
	out.Write(header)
	for _, r := range results {
		sent := ""
		if r.SentAt != nil {
			sent = r.SentAt.Format(time.RFC3339)
		}
		row := []string{r.Phone, r.Status, sent, plainCell(r.Error)}
		for _, column := range columns {
			row = append(row, plainCell(r.Values[column]))
		}
		out.Write(row)
	}
	out.Flush()
	return out.Error()
}

// plainCell keeps spreadsheets from running text as a formula.
func plainCell(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}

// ChangeBroadcast pauses, resumes or cancels a broadcast. A message that is on its way still arrives.
func (m *Manager) ChangeBroadcast(ctx context.Context, deviceID, id, action string) (Broadcast, error) {
	query, args := "", []any{}
	switch action {
	case "pause":
		query, args = `status = ? WHERE status IN (?, ?)`, []any{broadcastPaused, broadcastRunning, broadcastPaused}
	case "resume":
		query, args = `status = ?, problem = '' WHERE status IN (?, ?)`, []any{broadcastRunning, broadcastRunning, broadcastPaused}
	case "cancel":
		query, args = `status = ?, problem = '', file = NULL, finished_at = ? WHERE status IN (?, ?)`, []any{broadcastCancelled, time.Now().UnixMilli(), broadcastRunning, broadcastPaused}
	default:
		return Broadcast{}, InvalidBroadcast("the action must be pause, resume or cancel")
	}
	res, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_broadcasts SET `+query+` AND device_id = ? AND id = ?`), append(args, deviceID, id)...)
	if err != nil {
		return Broadcast{}, err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return Broadcast{}, err
	}
	if changed > 0 {
		m.broadcasts.forget(id)
		if action == "resume" {
			m.runBroadcasts(deviceID)
		}
	}
	b, err := m.Broadcast(ctx, deviceID, id)
	if err == nil && changed == 0 {
		err = ErrBroadcastState
	}
	return b, err
}

// DeleteBroadcast deletes a broadcast that has ended, with its report.
func (m *Manager) DeleteBroadcast(ctx context.Context, deviceID, id string) error {
	b, err := m.Broadcast(ctx, deviceID, id)
	if err != nil {
		return err
	}
	if b.Status == broadcastRunning || b.Status == broadcastPaused {
		return ErrBroadcastBusy
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, query := range []string{`DELETE FROM relix_broadcast_recipients WHERE broadcast_id = ?`, `DELETE FROM relix_broadcasts WHERE id = ?`} {
		if _, err := tx.ExecContext(ctx, m.rewrite(query), id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// broadcastFile returns the file of a broadcast.
func (m *Manager) broadcastFile(ctx context.Context, id string) ([]byte, error) {
	var sealed []byte
	if err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT file FROM relix_broadcasts WHERE id = ?`), id).Scan(&sealed); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNoBroadcast
		}
		return nil, err
	}
	return m.vault.openBytes(sealed, id, "file")
}

// broadcastKind says how a file is sent: photos and videos that WhatsApp shows in the chat, the rest as documents.
func broadcastKind(fileType string) whatsmeow.MediaType {
	switch fileType {
	case "image/jpeg", "image/png":
		return whatsmeow.MediaImage
	case "video/mp4":
		return whatsmeow.MediaVideo
	}
	return whatsmeow.MediaDocument
}

func broadcastMessage(b broadcastData, text string, up *whatsmeow.UploadResponse) *waE2E.Message {
	if up == nil {
		return &waE2E.Message{Conversation: proto.String(text)}
	}
	var caption *string
	if text != "" {
		caption = proto.String(text)
	}
	switch broadcastKind(b.FileType) {
	case whatsmeow.MediaImage:
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
			URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
			Mimetype: proto.String(b.FileType), Caption: caption,
		}}
	case whatsmeow.MediaVideo:
		return &waE2E.Message{VideoMessage: &waE2E.VideoMessage{
			URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
			Mimetype: proto.String(b.FileType), Caption: caption,
		}}
	}
	fileType, _, _ := strings.Cut(b.FileType, ";")
	return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
		URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
		Mimetype: proto.String(fileType), FileName: proto.String(b.FileName), Caption: caption,
	}}
}
