package whatsapp

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/matramdans/relix/config"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestMissedMessages(t *testing.T) {
	m := mustOpen(t, config.DatabaseConfig{Driver: "sqlite", DSN: t.TempDir() + "/relix.db"})
	d := linkedDevice(m)
	if !d.wac.AutomaticMessageRerequestFromPhone {
		t.Error("messages that can't be read aren't asked for from the phone")
	}
	answers := 0
	d.aiReply = func(*device, types.JID, types.JID, string, string) { answers++ }

	sent := time.Now().Add(-3 * time.Hour)
	stored := func() []Message {
		t.Helper()
		messages, _, err := m.ChatMessages(t.Context(), ownNumber, group.String(), "", 50)
		if err != nil {
			t.Fatal(err)
		}
		return messages
	}

	d.missed.ask = func() error { return nil }
	d.handleEvent(&events.OfflineSyncPreview{Total: 1, Messages: 1})
	d.handleEvent(&events.UndecryptableMessage{Info: types.MessageInfo{ID: "A"}})
	// The key of a group comes under the same ID as the message itself.
	d.handleEvent(incoming("A", group, budi, sent, &waE2E.Message{SenderKeyDistributionMessage: &waE2E.SenderKeyDistributionMessage{}}))
	d.handleEvent(incoming("A", group, budi, sent, textMessage("while you were away")))
	fromPhone := incoming("A", group, budi, sent, textMessage("while you were away"))
	fromPhone.UnavailableRequestID = "request"
	d.handleEvent(fromPhone)
	d.handleEvent(incoming("A", group, budi, sent, textMessage("while you were away")))
	d.handleEvent(&events.OfflineSyncCompleted{Count: 1})

	if got := stored(); len(got) != 1 || got[0].Text != "while you were away" || got[0].Time.Unix() != sent.Unix() {
		t.Errorf("stored %+v", got)
	}
	if answers != 0 {
		t.Error("the AI answered a message from hours ago")
	}
	d.handleEvent(incoming("C", budi, budi, time.Now(), textMessage("hello")))
	d.handleEvent(incoming("C", budi, budi, time.Now(), textMessage("hello")))
	if answers != 1 {
		t.Errorf("handled %d times, want once", answers)
	}

	// The other way around: only the phone has it.
	second := incoming("B", group, budi, sent, textMessage("only on the phone"))
	second.UnavailableRequestID = "request"
	d.handleEvent(second)
	if got := stored(); len(got) != 2 {
		t.Errorf("stored %d messages, want 2", len(got))
	}
}

func TestFinishEvents(t *testing.T) {
	d := &device{}
	d.handling.Add(1)
	done := make(chan struct{})
	go func() { d.finishEvents(5 * time.Second); close(done) }()
	select {
	case <-done:
		t.Fatal("didn't wait for the event")
	case <-time.After(50 * time.Millisecond):
	}
	d.handling.Add(-1)
	<-done
	// A failing handler still counts as finished, and doesn't stop Relix.
	d.handleEvent((*events.Message)(nil))
	if n := d.handling.Load(); n != 0 {
		t.Errorf("%d events left", n)
	}
}

func TestFirstConnectionFails(t *testing.T) {
	m := mustOpen(t, config.DatabaseConfig{Driver: "sqlite", DSN: t.TempDir() + "/relix.db"})
	d := linkedDevice(m)
	if err := d.wac.SetProxyAddress("http://127.0.0.1:1"); err != nil { // nothing listens there
		t.Fatal(err)
	}
	tries := make(chan struct{}, 10)
	hook := d.wac.AutoReconnectHook
	d.wac.AutoReconnectHook = func(err error) bool {
		again := hook(err)
		tries <- struct{}{}
		return again
	}
	if err := m.connect(d); err != nil {
		t.Fatalf("gave up: %v", err)
	}
	defer d.wac.Disconnect()
	select {
	case <-tries:
	case <-time.After(10 * time.Second):
		t.Fatal("didn't try again")
	}
}

// The nodes go through whatsmeow, so an update of it that breaks this shows here.
func TestMissedBatches(t *testing.T) {
	m := mustOpen(t, config.DatabaseConfig{Driver: "sqlite", DSN: t.TempDir() + "/relix.db"})
	d := linkedDevice(m)
	var asked atomic.Int32
	d.missed.ask = func() error { asked.Add(1); return nil }
	receive := func(node waBinary.Node) {
		t.Helper()
		data, err := waBinary.Marshal(node)
		if err != nil {
			t.Fatal(err)
		}
		d.wac.DangerousInternals().HandleFrame(t.Context(), data, make(chan *waBinary.Node, 1))
	}
	expect := func(want int32, when string) {
		t.Helper()
		time.Sleep(missedPause + 200*time.Millisecond)
		if n := asked.Load(); n != want {
			t.Errorf("asked %d times %s, want %d", n, when, want)
		}
	}
	missed := waBinary.Node{Tag: "message", Attrs: waBinary.Attrs{"id": "A", "offline": "1"}}
	live := waBinary.Node{Tag: "message", Attrs: waBinary.Attrs{"id": "B"}}
	done := waBinary.Node{Tag: "ib", Content: []waBinary.Node{{Tag: "offline", Attrs: waBinary.Attrs{"count": "3"}}}}

	d.handleEvent(&events.OfflineSyncPreview{Total: 0})
	expect(0, "without missed updates")
	d.handleEvent(&events.OfflineSyncPreview{Total: 3})
	expect(1, "at the start")
	receive(missed)
	receive(missed)
	expect(2, "after a batch")
	receive(live)
	expect(2, "after a new message")
	receive(missed)
	receive(done)
	expect(2, "after the end")
}
