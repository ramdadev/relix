package whatsapp

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow"
)

func TestRepeatRule(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 1, 30, 9, 0, 0, 0, jakarta) // a friday
	for name, c := range map[string]struct {
		rule RepeatRule
		sent int
		want []string
	}{
		"daily":           {RepeatRule{Repeat: "daily", Time: "09:00"}, 0, []string{"01-31 09:00", "02-01 09:00", "02-02 09:00"}},
		"later today":     {RepeatRule{Repeat: "daily", Time: "09:01"}, 0, []string{"01-30 09:01", "01-31 09:01", "02-01 09:01"}},
		"weekdays":        {RepeatRule{Repeat: "weekly", Weekdays: []string{"Friday", " monday", "friday"}, Time: "08:00"}, 0, []string{"02-02 08:00", "02-06 08:00", "02-09 08:00"}},
		"end of month":    {RepeatRule{Repeat: "monthly", Day: 31, Time: "07:30"}, 0, []string{"01-31 07:30", "02-28 07:30", "03-31 07:30"}},
		"start of month":  {RepeatRule{Repeat: "monthly", Day: 1, Time: "00:00"}, 0, []string{"02-01 00:00", "03-01 00:00", "04-01 00:00"}},
		"until a date":    {RepeatRule{Repeat: "daily", Time: "23:59", EndDate: "2026-01-31"}, 0, []string{"01-30 23:59", "01-31 23:59"}},
		"already over":    {RepeatRule{Repeat: "daily", Time: "08:00", EndDate: "2026-01-30"}, 0, nil},
		"two more to go":  {RepeatRule{Repeat: "daily", Time: "09:00", MaxSent: 5}, 3, []string{"01-31 09:00", "02-01 09:00"}},
		"all of them out": {RepeatRule{Repeat: "daily", Time: "09:00", MaxSent: 3}, 3, nil},
	} {
		c.rule.TimeZone = "Asia/Jakarta"
		if err := c.rule.check(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		var got []string
		for _, at := range c.rule.Upcoming(from.UTC(), c.sent, 3) {
			got = append(got, at.In(jakarta).Format("01-02 15:04"))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s = %v, want %v", name, got, c.want)
		}
	}

	// The clock goes from 02:00 to 03:00 here; it still goes out once that day.
	dst := RepeatRule{Repeat: "daily", Time: "02:30", TimeZone: "Europe/Berlin"}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	days := []int{}
	for _, at := range dst.Upcoming(time.Date(2026, 3, 28, 0, 0, 0, 0, berlin), 0, 3) {
		days = append(days, at.In(berlin).Day())
	}
	if !slices.Equal(days, []int{28, 29, 30}) {
		t.Errorf("days around the time change = %v", days)
	}

	for name, rule := range map[string]RepeatRule{
		"nothing":     {},
		"no weekdays": {Repeat: "weekly", Time: "09:00"},
		"bad weekday": {Repeat: "weekly", Weekdays: []string{"senin"}, Time: "09:00"},
		"day 32":      {Repeat: "monthly", Day: 32, Time: "09:00"},
		"time":        {Repeat: "daily", Time: "25:00"},
		"time zone":   {Repeat: "daily", Time: "09:00", TimeZone: "Mars/Base"},
		"end":         {Repeat: "daily", Time: "09:00", EndDate: "31-12-2026"},
		"max":         {Repeat: "daily", Time: "09:00", MaxSent: -1},
	} {
		if _, err := PreviewRepeating(rule); !errors.As(err, new(InvalidRepeating)) {
			t.Errorf("%s = %v", name, err)
		}
	}
}

func TestScheduling(t *testing.T) {
	m, err := NewManager(t.Context(), config.Config{Database: config.DatabaseConfig{DSN: filepath.Join(t.TempDir(), "relix.db")}})
	if err != nil {
		t.Fatal(err)
	}
	testScheduling(t, m)
}

func testScheduling(t *testing.T, m *Manager) {
	ctx := t.Context()
	p := newBroadcastPhone(m)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().Truncate(time.Second)

	// One time only.
	once := func(id string) ScheduledMessage {
		t.Helper()
		list, err := m.ListScheduledMessages(ctx, ownNumber)
		check(err)
		i := slices.IndexFunc(list, func(s ScheduledMessage) bool { return s.ID == id })
		return list[i]
	}
	msg, err := m.ScheduleMessage(ctx, ownNumber, "628999", "once", now.Add(time.Hour))
	check(err)
	p.offline = true
	m.processScheduled(ctx, now.Add(2*time.Hour))
	if s := once(msg.ID); s.Status != "pending" || s.SentAt != nil {
		t.Errorf("while offline = %+v", s)
	}
	p.offline, p.sendError = false, whatsmeow.ErrNotConnected
	m.processScheduled(ctx, now.Add(2*time.Hour))
	if s := once(msg.ID); s.Status != "pending" {
		t.Errorf("connection gone = %+v", s)
	}
	p.sendError = nil
	m.processScheduled(ctx, now.Add(2*time.Hour))
	m.processScheduled(ctx, now.Add(2*time.Hour))
	if s := once(msg.ID); s.Status != "sent" || s.SentAt == nil || !slices.Equal(p.sent, []string{"628999: once"}) {
		t.Errorf("back online = %+v, %v", s, p.sent)
	}
	msg, err = m.ScheduleMessage(ctx, ownNumber, "628999", "old", now.Add(time.Hour))
	check(err)
	m.processScheduled(ctx, now.Add(26*time.Hour))
	if s := once(msg.ID); s.Status != "failed" || s.Error != scheduledTooLate {
		t.Errorf("too late = %+v", s)
	}
	msg, err = m.ScheduleMessage(ctx, ownNumber, "628999", "crash", now.Add(time.Hour))
	check(err)
	_, err = m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_scheduled_messages SET status = 'sending' WHERE id = ?`), msg.ID)
	check(err)
	check(m.initSchedules(ctx)) // as after a restart
	m.processScheduled(ctx, now.Add(2*time.Hour))
	if s := once(msg.ID); s.Status != "failed" || s.Error != stoppedWhileSending || len(p.sent) != 1 {
		t.Errorf("after a crash = %+v, %v", s, p.sent)
	}

	// Repeating.
	p.sent = nil
	rule := RepeatRule{Repeat: "daily", Time: now.Add(-time.Minute).UTC().Format("15:04"), TimeZone: "UTC", MaxSent: 3}
	entry := NewRepeating{Phone: "+62 899 9999", repeatingData: repeatingData{Message: " daily ", RepeatRule: rule}}
	if _, err := m.CreateRepeating(ctx, "628404", entry); !errors.As(err, new(InvalidRepeating)) {
		t.Errorf("unknown number = %v", err)
	}
	r, err := m.CreateRepeating(ctx, ownNumber, entry)
	check(err)
	if r.Phone != "628999999" || r.Message != "daily" || r.Status != repeatingActive || len(r.Next) != 3 || r.LastRun != nil {
		t.Fatalf("created = %+v", r)
	}
	var stored string
	check(m.db.QueryRowContext(ctx, m.rewrite(`SELECT data FROM relix_repeating WHERE id = ?`), r.ID).Scan(&stored))
	if stored == "" || stored[0] == '{' {
		t.Errorf("stored readable: %s", stored)
	}
	get := func() Repeating {
		t.Helper()
		got, err := m.GetRepeating(ctx, ownNumber, r.ID)
		check(err)
		return got
	}
	first := r.Next[0]
	m.processScheduled(ctx, first.Add(-time.Second))
	p.offline = true
	m.processScheduled(ctx, first.Add(time.Minute))
	if got := get(); len(p.sent) != 0 || !got.Next[0].Equal(first) {
		t.Errorf("before it is due or online: %v, %+v", p.sent, got)
	}
	p.offline = false
	m.processScheduled(ctx, first.Add(59*time.Minute))
	m.processScheduled(ctx, first.Add(59*time.Minute))
	if got := get(); len(p.sent) != 1 || got.Sent != 1 || got.LastRun.Status != runSent || !got.Next[0].Equal(r.Next[1]) || len(got.Next) != 2 {
		t.Errorf("first time: %v, %+v", p.sent, got)
	}
	// Two days missed: both are noted, nothing is caught up.
	m.processScheduled(ctx, r.Next[2].Add(2*time.Hour))
	runs, err := m.RepeatingRuns(ctx, ownNumber, r.ID)
	check(err)
	if len(p.sent) != 1 || len(runs) != 3 || runs[0].Status != runSkipped || runs[1].Error != repeatingTooLate || runs[2].Status != runSent {
		t.Errorf("missed: %v, %+v", p.sent, runs)
	}
	if h := m.outboxHealth(ctx); h.ScheduledFailed < 2 || h.Status != healthWarning {
		t.Errorf("health = %+v", h)
	}

	before := get()
	skipped, err := m.ChangeRepeating(ctx, ownNumber, r.ID, "skip")
	check(err)
	if skipped.Next[0].Equal(before.Next[0]) || skipped.LastRun.Error != repeatingSkippedBy {
		t.Errorf("skipped = %+v", skipped)
	}
	paused, err := m.ChangeRepeating(ctx, ownNumber, r.ID, "pause")
	check(err)
	if paused.Status != repeatingPaused || len(paused.Next) != 0 {
		t.Errorf("paused = %+v", paused)
	}
	m.processScheduled(ctx, skipped.Next[0].Add(time.Minute))
	if _, err := m.ChangeRepeating(ctx, ownNumber, r.ID, "skip"); !errors.Is(err, ErrRepeatingState) || len(p.sent) != 1 {
		t.Errorf("skipping while paused = %v, %v", err, p.sent)
	}
	entry.Message = "changed"
	if got, err := m.UpdateRepeating(ctx, ownNumber, r.ID, entry); err != nil || got.Status != repeatingPaused || got.Message != "changed" {
		t.Errorf("changed while paused = %+v, %v", got, err)
	}
	resumed, err := m.ChangeRepeating(ctx, ownNumber, r.ID, "resume")
	check(err)
	if !resumed.Next[0].Equal(skipped.Next[0]) { // what was skipped stays skipped
		t.Errorf("resumed at %v, want %v", resumed.Next[0], skipped.Next[0])
	}

	// A failure is noted without trying again, and doesn't count as sent.
	p.sendError = errors.New("refused")
	m.processScheduled(ctx, resumed.Next[0].Add(time.Minute))
	if got := get(); got.LastRun.Status != runFailed || got.LastRun.Error != "refused" || got.Sent != 1 {
		t.Errorf("failed = %+v", got.LastRun)
	}
	p.sendError = nil
	// Relix stopped after sending, before it planned the next one.
	due := get().Next[0]
	check(m.noteRun(ctx, ownNumber, r.ID, due.UnixMilli(), runSending, ""))
	check(m.initSchedules(ctx))
	m.processScheduled(ctx, due.Add(time.Minute))
	if got := get(); len(p.sent) != 1 || got.LastRun.Error != stoppedWhileSending || !got.Next[0].After(due) {
		t.Errorf("after a crash: %v, %+v", p.sent, got)
	}
	for range 2 {
		m.processScheduled(ctx, get().Next[0].Add(time.Minute))
	}
	if got := get(); got.Status != repeatingFinished || got.Sent != 3 || len(got.Next) != 0 || p.sent[2] != "628999999: changed" {
		t.Errorf("finished = %+v, %v", got, p.sent)
	}
	if _, err := m.UpdateRepeating(ctx, ownNumber, r.ID, entry); !errors.As(err, new(InvalidRepeating)) {
		t.Errorf("nothing left to send = %v", err)
	}
	entry.MaxSent = 4
	if got, err := m.UpdateRepeating(ctx, ownNumber, r.ID, entry); err != nil || got.Status != repeatingActive || len(got.Next) != 1 {
		t.Errorf("one more = %+v, %v", got, err)
	}
	if list, err := m.ListRepeating(ctx, ownNumber); err != nil || len(list) != 1 {
		t.Errorf("list = %+v, %v", list, err)
	}
	for i := range int64(repeatingKeep + 5) {
		check(m.noteRun(ctx, ownNumber, r.ID, i, runSent, ""))
	}
	if runs, err := m.RepeatingRuns(ctx, ownNumber, r.ID); err != nil || len(runs) != repeatingKeep {
		t.Errorf("%d runs kept, %v", len(runs), err)
	}
	check(m.DeleteRepeating(ctx, ownNumber, r.ID))
	if err := m.DeleteRepeating(ctx, ownNumber, r.ID); !errors.Is(err, ErrNoRepeating) {
		t.Errorf("deleted twice = %v", err)
	}
}
