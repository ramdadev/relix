package whatsapp

import (
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

const (
	missedBatch = 100 // updates to ask for at a time
	// aiMaxAge keeps the AI from answering everything that came in while Relix was off.
	aiMaxAge = 15 * time.Minute
)

// missedPause is how long nothing may arrive before the next batch is asked for.
var missedPause = 500 * time.Millisecond

// catchUp gets what WhatsApp kept while Relix was offline. Like WhatsApp Web, it has to ask for
// each batch: without that, WhatsApp sends only the first few updates. whatsmeow doesn't ask.
type catchUp struct {
	ask func() error

	mu     sync.Mutex
	active bool
	timer  *time.Timer
}

// start begins when WhatsApp says how much there is.
func (c *catchUp) start(total int) {
	c.stop()
	if total == 0 {
		return
	}
	c.mu.Lock()
	c.active = true
	c.mu.Unlock()
	c.next()
}

func (c *catchUp) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.active = false
	if c.timer != nil {
		c.timer.Stop()
	}
}

func (c *catchUp) next() {
	c.mu.Lock()
	active := c.active
	c.mu.Unlock()
	if !active {
		return
	}
	if err := c.ask(); err != nil { // a new connection starts over
		slog.Warn("asking WhatsApp for missed messages failed", "err", err)
		c.stop()
	}
}

// arrived sees everything WhatsApp sends, before it is handled.
func (c *catchUp) arrived(node *waBinary.Node) {
	if node.Tag == "ib" {
		if _, done := node.GetOptionalChildByTag("offline"); done {
			c.stop()
		}
		return
	}
	if _, missed := node.Attrs["offline"]; !missed {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.active {
		return
	}
	if c.timer != nil {
		c.timer.Stop()
	}
	c.timer = time.AfterFunc(missedPause, c.next)
}

// nodeWatcher is a silent logger that passes on what arrives. whatsmeow has no event for that,
// but gives each node to its log.
type nodeWatcher struct {
	waLog.Logger
	arrived func(*waBinary.Node)
}

func (w nodeWatcher) Sub(module string) waLog.Logger {
	if module == "Recv" {
		return w
	}
	return w.Logger
}

func (w nodeWatcher) Debugf(_ string, args ...any) {
	if len(args) == 1 {
		if node, ok := args[0].(*waBinary.Node); ok {
			w.arrived(node)
		}
	}
}

// repeated reports whether a message was handled before. One that couldn't be read is asked for
// from both its sender and the phone, so it can arrive twice.
func (d *device) repeated(evt *events.Message) bool {
	if kind, _, _, _ := describe(evt.Message); kind == "" {
		return false
	}
	var known *events.Message
	if evt.UnavailableRequestID != "" {
		known = d.lookup(evt.Info.ID)
	} else {
		d.msgMu.RLock()
		known = d.msgCache[evt.Info.ID]
		d.msgMu.RUnlock()
	}
	if known == nil {
		return false
	}
	// Group messages can come in two parts under one ID, the first with only a key.
	kind, _, _, _ := describe(known.Message)
	return kind != ""
}

// finishEvents waits until what already arrived is stored: WhatsApp doesn't send it again in a
// form that can be read.
func (d *device) finishEvents(limit time.Duration) {
	for end := time.Now().Add(limit); d.handling.Load() > 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			slog.Warn("stopping while messages are still being stored", "device", d.number())
			return
		}
	}
}

// logPanic keeps an error in handling one event from stopping Relix, and shows it in the log.
func logPanic(evt any) {
	if err := recover(); err != nil {
		slog.Error("handling an event failed", "type", fmt.Sprintf("%T", evt), "err", err, "stack", string(debug.Stack()))
	}
}
