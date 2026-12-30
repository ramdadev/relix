package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestFillIn(t *testing.T) {
	values := map[string]string{"Name": "Maya", " order no ": "A-1", "empty": ""}
	for message, want := range map[string]string{
		"Hi {name}, {Order No} and { NAME }": "Hi Maya, A-1 and Maya",
		"{empty}.":                           ".",
		"no tags {} {\n}":                    "no tags {} {\n}",
	} {
		if got, missing := fillIn(message, values); got != want || missing != "" {
			t.Errorf("fillIn(%q) = %q, %q", message, got, missing)
		}
	}
	if _, missing := fillIn("{name} {price} {x}", values); missing != "{price}" {
		t.Errorf("missing = %q", missing)
	}
	// A value that looks like a tag stays as it is.
	if got, _ := fillIn("{a}", map[string]string{"a": "{b}", "b": "no"}); got != "{b}" {
		t.Errorf("nested = %q", got)
	}
}

func TestRecipientAddress(t *testing.T) {
	for phone, want := range map[string]string{
		"+62 812-3456.7890": "6281234567890", "120363@g.us": "120363@g.us", " 628111222 ": "628111222",
		"0812345678": "", "abc": "", "12": "", "@g.us": "", "me@example.com": "", "6281234567890123": "", "6.28E+12": "",
	} {
		if got, err := recipientAddress(phone); got != want || (err == nil) != (want != "") {
			t.Errorf("recipientAddress(%q) = %q, %v", phone, got, err)
		}
	}
}

func TestSendingHours(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 1, day, hour, minute, 0, 0, jakarta) }
	for _, c := range []struct {
		from, until string
		now, want   time.Time
	}{
		{"", "", at(31, 3, 0), at(31, 3, 0)},
		{"08:00", "20:00", at(31, 8, 0), at(31, 8, 0)},
		{"08:00", "20:00", at(31, 7, 59), at(31, 8, 0)},
		{"08:00", "20:00", at(31, 20, 0), at(32, 8, 0)},
		{"20:00", "02:00", at(31, 1, 59), at(31, 1, 59)},
		{"20:00", "02:00", at(31, 23, 0), at(31, 23, 0)},
		{"20:00", "02:00", at(31, 2, 0), at(31, 20, 0)},
	} {
		s := BroadcastSettings{SendFrom: c.from, SendUntil: c.until, TimeZone: "Asia/Jakarta"}
		if got := s.opensAt(c.now.UTC()); !got.Equal(c.want) {
			t.Errorf("%s-%s at %s opens %s, want %s", c.from, c.until, c.now, got.In(jakarta), c.want)
		}
	}
	start, end := BroadcastSettings{TimeZone: "Asia/Jakarta"}.today(at(31, 3, 0).UTC())
	if !start.Equal(at(31, 0, 0)) || !end.Equal(at(32, 0, 0)) {
		t.Errorf("today = %s to %s", start, end)
	}
}

// broadcastPhone is a linked number whose WhatsApp is faked.
type broadcastPhone struct {
	*device
	offline   bool
	sent      []string
	uploads   int
	sendError error
	onSend    func(id string)
}

func newBroadcastPhone(m *Manager) *broadcastPhone {
	p := &broadcastPhone{device: linkedDevice(m)}
	p.online = func() bool { return !p.offline }
	p.findOnWhatsApp = func(_ context.Context, phones []string) ([]types.IsOnWhatsAppResponse, error) {
		number := strings.TrimPrefix(phones[0], "+")
		return []types.IsOnWhatsAppResponse{{IsIn: !strings.HasSuffix(number, "404"), PhoneNumber: types.NewJID(number, types.DefaultUserServer)}}, nil
	}
	p.upload = func(context.Context, []byte, whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		p.uploads++
		return whatsmeow.UploadResponse{URL: "https://file"}, nil
	}
	p.transmit = func(_ context.Context, to types.JID, msg *waE2E.Message) (whatsmeow.SendResponse, error) {
		if p.sendError != nil {
			return whatsmeow.SendResponse{}, p.sendError
		}
		p.sent = append(p.sent, to.User+": "+msg.GetConversation()+msg.GetImageMessage().GetCaption()+msg.GetDocumentMessage().GetFileName())
		id := fmt.Sprintf("B%d", len(p.sent))
		if p.onSend != nil {
			p.onSend(id)
		}
		return whatsmeow.SendResponse{ID: id, Timestamp: time.Now()}, nil
	}
	return p
}

func (p *broadcastPhone) receipt(id string, kind types.ReceiptType) {
	p.handleEvent(&events.Receipt{MessageSource: types.MessageSource{Chat: budi, Sender: budi}, MessageIDs: []string{id}, Type: kind})
}

// quietBroadcasts keeps runners from starting, so tests take each step themselves.
func quietBroadcasts(m *Manager) {
	m.broadcasts.mu.Lock()
	m.broadcasts.runners[ownNumber] = make(chan struct{}, 1)
	m.broadcasts.mu.Unlock()
}

func testBroadcasts(t *testing.T, m *Manager) {
	ctx := t.Context()
	quietBroadcasts(m)
	p := newBroadcastPhone(m)
	step := func(wantIdle bool) time.Duration {
		t.Helper()
		pause, idle, err := m.broadcastStep(ctx, ownNumber)
		if err != nil || idle != wantIdle {
			t.Fatalf("step = %s, idle %v, %v", pause, idle, err)
		}
		return pause
	}
	people := func(phones ...string) (list []BroadcastRecipient) {
		for _, phone := range phones {
			list = append(list, BroadcastRecipient{Phone: phone, Values: map[string]string{"name": "N" + phone}})
		}
		return list
	}
	start := func(b NewBroadcast) Broadcast {
		t.Helper()
		if b.Settings == (BroadcastSettings{}) {
			b.Settings = BroadcastSettings{MinDelay: 3, MaxDelay: 4}
		}
		got, err := m.StartBroadcast(ctx, ownNumber, b)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	statuses := func(id string) string {
		t.Helper()
		results, err := m.BroadcastResults(ctx, ownNumber, id, "", 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		var list []string
		for _, r := range results {
			list = append(list, r.Status)
		}
		return strings.Join(list, " ")
	}
	get := func(id string) Broadcast {
		t.Helper()
		b, err := m.Broadcast(ctx, ownNumber, id)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	// Personal texts, a number without WhatsApp, and receipts.
	b := start(NewBroadcast{Name: "Orders", Message: "Hi {name}", Recipients: people("+62 8333000", "62800404", "628444000")})
	if b.Status != "running" || b.Total != 3 || b.Counts["pending"] != 3 {
		t.Errorf("started = %+v", b)
	}
	p.offline = true
	step(true)
	if got := get(b.ID); got.Waiting != "offline" {
		t.Errorf("waiting = %q", got.Waiting)
	}
	p.offline = false
	p.onSend = func(id string) { p.receipt(id, types.ReceiptTypeRead) } // before the answer to sending
	if pause := step(false); pause < 3*time.Second || pause > 4*time.Second+time.Millisecond {
		t.Errorf("pause = %s", pause)
	}
	p.onSend = nil
	step(false)
	step(false)
	p.receipt("B2", types.ReceiptTypeDelivered)
	p.receipt("B1", types.ReceiptTypeDelivered)
	step(false)
	if got := statuses(b.ID); got != "read skipped delivered" {
		t.Errorf("statuses = %s", got)
	}
	if len(p.sent) != 2 || p.sent[0] != "628333000: Hi N+62 8333000" || p.sent[1] != "628444000: Hi N628444000" {
		t.Errorf("sent = %q", p.sent)
	}
	if got := get(b.ID); got.Status != "finished" || got.FinishedAt == nil || got.Counts["read"] != 1 || got.Name != "Orders" {
		t.Errorf("finished = %+v", got)
	}
	if pause := step(true); pause != 0 {
		t.Errorf("nothing is running, but it waits %s", pause)
	}
	var report strings.Builder
	if err := m.WriteBroadcastReport(ctx, &report, ownNumber, b.ID); err != nil || !strings.Contains(report.String(), "62800404,skipped,,This number isn't on WhatsApp.,N62800404") {
		t.Errorf("report = %s, %v", report.String(), err)
	}
	if list, err := m.BroadcastResults(ctx, ownNumber, b.ID, "delivered", 5, 0); err != nil || len(list) != 1 || list[0].Position != 3 || list[0].SentAt == nil {
		t.Errorf("delivered = %+v, %v", list, err)
	}

	// The file goes up once and is deleted at the end.
	b = start(NewBroadcast{Message: "Hi", File: []byte("%PDF-1.4"), FileName: "list.pdf", Recipients: people("628333000", "628444000")})
	step(false)
	step(false)
	if data, err := m.broadcastFile(ctx, b.ID); err != nil || string(data) != "%PDF-1.4" {
		t.Errorf("file = %q, %v", data, err)
	}
	step(false)
	if data, err := m.broadcastFile(ctx, b.ID); err != nil || len(data) != 0 {
		t.Errorf("file at the end = %q, %v", data, err)
	}
	if p.uploads != 1 || p.sent[len(p.sent)-1] != "628444000: list.pdf" {
		t.Errorf("%d uploads, sent %q", p.uploads, p.sent)
	}

	// Four went out today, so a limit of five leaves one.
	limit := BroadcastSettings{MinDelay: 1, MaxDelay: 1, DailyLimit: 5}
	b = start(NewBroadcast{Message: "Hi", Settings: limit, Recipients: people("628333000", "628444000")})
	time.Sleep(2 * time.Millisecond) // so that this one is older
	second := start(NewBroadcast{Message: "Second", Recipients: people("628555000")})
	step(false)
	if got := get(second.ID); got.Waiting != "queue" {
		t.Errorf("the second one is %q", got.Waiting)
	}
	step(false) // the limit stops the first one, so the second one goes
	if got := get(b.ID); got.Waiting != "daily_limit" || got.NextAt == nil || got.Counts["pending"] != 1 {
		t.Errorf("at the limit = %+v", got)
	}
	if got := p.sent[len(p.sent)-1]; got != "628555000: Second" {
		t.Errorf("last sent = %q", got)
	}

	// Pause, resume, cancel, delete.
	change := func(id, action, want string) {
		t.Helper()
		if got, err := m.ChangeBroadcast(ctx, ownNumber, id, action); err != nil || got.Status != want {
			t.Errorf("%s = %q, %v", action, got.Status, err)
		}
	}
	change(b.ID, "pause", "paused")
	step(false)
	if pause := step(true); pause != 0 {
		t.Errorf("a paused broadcast waits %s", pause)
	}
	change(b.ID, "resume", "running")
	if err := m.DeleteBroadcast(ctx, ownNumber, b.ID); !errors.Is(err, ErrBroadcastBusy) {
		t.Errorf("deleting a running one: %v", err)
	}
	change(b.ID, "cancel", "cancelled")
	if _, err := m.ChangeBroadcast(ctx, ownNumber, b.ID, "resume"); !errors.Is(err, ErrBroadcastState) {
		t.Errorf("resuming a cancelled one: %v", err)
	}
	if _, err := m.ChangeBroadcast(ctx, "other", b.ID, "resume"); !errors.Is(err, ErrNoBroadcast) {
		t.Errorf("another number: %v", err)
	}
	if err := m.DeleteBroadcast(ctx, ownNumber, b.ID); err != nil {
		t.Error(err)
	}
	if _, err := m.Broadcast(ctx, ownNumber, b.ID); !errors.Is(err, ErrNoBroadcast) {
		t.Errorf("after deleting: %v", err)
	}

	// Being cut off is no failure, but five failures in a row stop it.
	b = start(NewBroadcast{Message: "Hi", Recipients: people("628331000", "628332000", "628333000", "628334000", "628335000", "628336000")})
	p.sendError = whatsmeow.ErrNotConnected
	step(false)
	if got := statuses(b.ID); strings.Contains(got, "failed") {
		t.Errorf("after being cut off = %s", got)
	}
	p.sendError = errors.New("refused")
	for range 5 {
		step(false)
	}
	if got := get(b.ID); got.Status != "paused" || got.Problem != pausedAfterFailures || got.Counts["failed"] != 5 || got.Counts["pending"] != 1 {
		t.Errorf("after five failures = %+v", got)
	}
	p.sendError = nil
	change(b.ID, "resume", "running")

	// Whatever was on its way when Relix stopped isn't sent again.
	if _, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_broadcast_recipients SET status = 'sending' WHERE broadcast_id = ? AND position = 5`), b.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.resumeBroadcasts(ctx); err != nil {
		t.Fatal(err)
	}
	if list, err := m.BroadcastResults(ctx, ownNumber, b.ID, "failed", 0, 0); err != nil || len(list) != 6 || list[5].Error != stoppedWhileSending {
		t.Errorf("after a restart = %+v, %v", list, err)
	}
	step(false)
	if got := get(b.ID); got.Status != "finished" {
		t.Errorf("status = %s", got.Status)
	}
	if list, err := m.Broadcasts(ctx, ownNumber); err != nil || len(list) != 4 || list[0].ID != b.ID {
		t.Errorf("list = %+v, %v", list, err)
	}
}

func TestInvalidBroadcasts(t *testing.T) {
	m := mustOpen(t, config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")})
	quietBroadcasts(m)
	linkedDevice(m)
	valid := func() NewBroadcast {
		return NewBroadcast{Message: "Hi", Recipients: []BroadcastRecipient{{Phone: "628333000"}}, Settings: DefaultBroadcastSettings}
	}
	for name, change := range map[string]func(b *NewBroadcast){
		"message or a file":   func(b *NewBroadcast) { b.Message = " " },
		"recipients required": func(b *NewBroadcast) { b.Recipients = nil },
		"at most 10000":       func(b *NewBroadcast) { b.Recipients = slices.Repeat(b.Recipients, MaxBroadcastRecipients+1) },
		"country code":        func(b *NewBroadcast) { b.Recipients[0].Phone = "0812345678" },
		"no value for {name}": func(b *NewBroadcast) { b.Message = "Hi {name}" },
		"is empty": func(b *NewBroadcast) {
			b.Message, b.Recipients[0].Values = "{name}", map[string]string{"name": ""}
		},
		"is too long": func(b *NewBroadcast) { b.Message = strings.Repeat("x", maxBroadcastMessage+1) },
		"1 to 3600":   func(b *NewBroadcast) { b.Settings.MaxDelay = 1 },
		"time_zone":   func(b *NewBroadcast) { b.Settings.TimeZone = "Mars" },
		"send_from":   func(b *NewBroadcast) { b.Settings.SendFrom = "08:00" },
		"negative":    func(b *NewBroadcast) { b.Settings.DailyLimit = -1 },
	} {
		b := valid()
		change(&b)
		invalid := InvalidBroadcast("")
		if _, err := m.StartBroadcast(t.Context(), ownNumber, b); !errors.As(err, &invalid) || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := m.StartBroadcast(t.Context(), "pending-id", valid()); err == nil {
		t.Error("a number that isn't linked can't send")
	}
	b := valid()
	b.Recipients = slices.Repeat(b.Recipients, MaxBroadcastRecipients)
	if got, err := m.StartBroadcast(t.Context(), ownNumber, b); err != nil || got.Total != MaxBroadcastRecipients {
		t.Errorf("a full list = %d, %v", got.Total, err)
	}
}

// TestBroadcastRunner checks that broadcasts really run by themselves, and stop on pause.
func TestBroadcastRunner(t *testing.T) {
	m := mustOpen(t, config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")})
	out := make(chan string, 10)
	d := newBroadcastPhone(m)
	d.transmit = func(_ context.Context, to types.JID, _ *waE2E.Message) (whatsmeow.SendResponse, error) {
		out <- to.User
		return whatsmeow.SendResponse{ID: "R" + to.User}, nil
	}
	b, err := m.StartBroadcast(t.Context(), ownNumber, NewBroadcast{
		Message: "Hi", Settings: BroadcastSettings{MinDelay: 1, MaxDelay: 1},
		Recipients: []BroadcastRecipient{{Phone: "628331000"}, {Phone: "628332000"}, {Phone: "628333000"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	first := <-out
	started := time.Now()
	second := <-out
	if took := time.Since(started); first != "628331000" || second != "628332000" || took < 900*time.Millisecond {
		t.Errorf("sent %s, then %s after %s", first, second, took)
	}
	if _, err := m.ChangeBroadcast(t.Context(), ownNumber, b.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	select {
	case to := <-out:
		t.Errorf("sent to %s while paused", to)
	case <-time.After(1500 * time.Millisecond):
	}
	if _, err := m.ChangeBroadcast(t.Context(), ownNumber, b.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	if to := <-out; to != "628333000" {
		t.Errorf("sent to %s", to)
	}
	for range 50 {
		if got, _ := m.Broadcast(t.Context(), ownNumber, b.ID); got.Status == "finished" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("the broadcast didn't finish")
}
