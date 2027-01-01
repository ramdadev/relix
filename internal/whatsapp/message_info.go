package whatsapp

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// ErrNotSent means there is no such message from this number, so nobody has received or read it.
var ErrNotSent = errors.New("this message was not sent from this number, or Relix no longer has it")

// MessageInfo tells who received and read a message from this number, and when.
type MessageInfo struct {
	ID       string          `json:"id"`
	Chat     string          `json:"chat"`
	Status   string          `json:"status,omitempty"`
	Time     time.Time       `json:"time"`
	Receipts []PersonReceipt `json:"receipts"` // everyone in the chat when it was sent, the furthest first
}

// PersonReceipt is how far a message got for one person. The times are missing when they aren't known.
type PersonReceipt struct {
	JID         string     `json:"jid"`
	Name        string     `json:"name,omitempty"`
	Status      string     `json:"status"`
	DeliveredAt *time.Time `json:"delivered_at,omitempty"`
	ReadAt      *time.Time `json:"read_at,omitempty"`
}

// MessageInfo returns who received and read a message from this number.
func (m *Manager) MessageInfo(ctx context.Context, deviceID, id string) (MessageInfo, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return MessageInfo{}, fmt.Errorf("device %q not found", deviceID)
	}
	info := MessageInfo{ID: id, Receipts: []PersonReceipt{}}
	level, people, err := m.readReceipts(ctx, d.number(), &info)
	if err != nil {
		return MessageInfo{}, err
	}
	info.Status = statusOf(d.number(), info.Chat, level)
	chat := parseJID(info.Chat)
	if d.isOwn(chat) {
		return info, nil
	}
	if chat.Server != types.GroupServer {
		// The ticks are also known from the phone, and for messages from before the times were kept.
		one := personTimes{jid: info.Chat, level: max(level, receiptSent)}
		for _, p := range people {
			one.level = max(one.level, p.level)
			one.delivered, one.read = cmp.Or(one.delivered, p.delivered), cmp.Or(one.read, p.read)
		}
		people = []personTimes{one}
	}
	names := d.mentions()
	for _, p := range people {
		jid := d.phoneJID(parseJID(p.jid), types.EmptyJID)
		info.Receipts = append(info.Receipts, PersonReceipt{
			JID: jid.String(), Name: names.person(ctx, jid), Status: receiptStatus[max(p.level, receiptSent)],
			DeliveredAt: knownTime(p.delivered), ReadAt: knownTime(p.read),
		})
	}
	slices.SortStableFunc(info.Receipts, func(a, b PersonReceipt) int {
		return cmp.Or(
			cmp.Compare(slices.Index(receiptStatus[:], b.Status), slices.Index(receiptStatus[:], a.Status)),
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.JID, b.JID),
		)
	})
	return info, nil
}

type personTimes struct {
	jid             string
	level           int
	delivered, read int64
}

func knownTime(unix int64) *time.Time {
	if unix == 0 {
		return nil
	}
	at := time.Unix(unix, 0)
	return &at
}

func (m *Manager) readReceipts(ctx context.Context, deviceID string, info *MessageInfo) (level int, people []personTimes, err error) {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	var pos int64
	err = db.QueryRowContext(ctx, db.sql(`SELECT chat, receipt, pos FROM relix_messages
		WHERE device_id = ? AND id = ? AND from_me = 1 AND revoked = 0 AND chat <> 'status@broadcast'`), deviceID, info.ID).Scan(&info.Chat, &level, &pos)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotSent
	}
	if err != nil {
		return 0, nil, err
	}
	info.Time = time.Unix(pos/posPerSecond, 0)
	rows, err := db.QueryContext(ctx, db.sql(`SELECT member, level, delivered_at, read_at FROM relix_group_receipts WHERE device_id = ? AND id = ?`), deviceID, info.ID)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p personTimes
		if err := rows.Scan(&p.jid, &p.level, &p.delivered, &p.read); err != nil {
			return 0, nil, err
		}
		people = append(people, p)
	}
	return level, people, rows.Err()
}

// storePrivateReceipt keeps when the other person received or read a message.
func (m *Manager) storePrivateReceipt(ctx context.Context, deviceID, id, person string, level int, at time.Time) error {
	delivered, read := receiptTimes(level, at)
	// A receipt can come before its message is stored, so this doesn't look for that.
	_, err := m.changeMessages(ctx, `INSERT INTO relix_group_receipts (device_id, id, member, sent, level, delivered_at, read_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (device_id, id, member) DO UPDATE SET
			level = CASE WHEN excluded.level > relix_group_receipts.level THEN excluded.level ELSE relix_group_receipts.level END,
			delivered_at = CASE WHEN relix_group_receipts.delivered_at = 0 THEN excluded.delivered_at ELSE relix_group_receipts.delivered_at END,
			read_at = CASE WHEN relix_group_receipts.read_at = 0 THEN excluded.read_at ELSE relix_group_receipts.read_at END`,
		deviceID, id, person, time.Now().Unix(), level, delivered, read)
	return err
}

// receiptTimes returns the time for the column a receipt is about, and 0 for the other.
func receiptTimes(level int, at time.Time) (delivered, read int64) {
	if at.IsZero() {
		at = time.Now()
	}
	if level >= receiptRead {
		return 0, at.Unix()
	}
	return at.Unix(), 0
}
