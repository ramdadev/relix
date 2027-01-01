package whatsapp

import (
	"context"
	"database/sql"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Group members each send their own receipts. Like on the phone, a message counts as delivered or
// read when that is so for everyone who was in the group when it was sent.

const (
	// receiptDays is how long a message is followed, and who received and read it is kept.
	receiptDays   = 30
	memberTimeout = 5 * time.Second
)

type groupReceipt struct {
	members []string // the addresses of one member
	level   int
	at      time.Time // when it came in
	sent    time.Time // when the member received or read the message
}

// membersOf returns who is in a group. It asks WhatsApp only once for each group.
func (d *device) membersOf(ctx context.Context, group types.JID) ([]types.JID, error) {
	data, err := d.wac.DangerousInternals().GetCachedGroupData(ctx, group)
	if err != nil || data == nil || data.CommunityAnnouncementGroup { // these hide their members
		return nil, err
	}
	return data.Members, nil
}

// followGroupMessage remembers who has to receive a message from this number, which was just stored.
func (d *device) followGroupMessage(ctx context.Context, evt *events.Message) {
	kind, _, _, _ := describe(evt.Message)
	if !evt.Info.IsFromMe || evt.Info.Chat.Server != types.GroupServer || kind == "" {
		return
	}
	id := evt.Info.ID
	ctx, cancel := context.WithTimeout(ctx, memberTimeout)
	defer cancel()
	jids, err := d.groupMembers(ctx, evt.Info.Chat)
	if err != nil {
		slog.Warn("reading the members of a group failed, so a message stays at one tick", "device", d.number(), "id", id, "err", err)
		return
	}
	var members []string
	for _, jid := range jids {
		if !d.isOwn(jid) {
			members = append(members, jid.ToNonAD().String())
		}
	}
	if err := d.mgr.addGroupReceipts(ctx, d.number(), id, evt.Info.Timestamp, members); err != nil {
		slog.Warn("storing the members for a message failed", "device", d.number(), "id", id, "err", err)
		return
	}
	d.receiptMu.Lock()
	early := d.groupReceipts[id]
	delete(d.groupReceipts, id)
	d.receiptMu.Unlock()
	for _, r := range early {
		d.storeGroupReceipt(ctx, id, r)
	}
}

// groupReceiptToInbox handles what one member received or read.
func (d *device) groupReceiptToInbox(ctx context.Context, v *events.Receipt, level int) {
	r := groupReceipt{level: level, at: time.Now(), sent: v.Timestamp}
	add := func(jid types.JID) {
		if address := jid.ToNonAD().String(); !jid.IsEmpty() && !slices.Contains(r.members, address) {
			r.members = append(r.members, address)
		}
	}
	// The group may list this member by number while the receipt has the hidden ID, or the reverse.
	phone := d.phoneJID(v.Sender, v.SenderAlt)
	add(v.Sender)
	add(v.SenderAlt)
	add(phone)
	if phone.Server == types.DefaultUserServer {
		if lid, err := d.wac.Store.LIDs.GetLIDForPN(ctx, phone); err == nil {
			add(lid)
		}
	}
	for _, id := range v.MessageIDs {
		if d.storeGroupReceipt(ctx, id, r) {
			continue
		}
		d.receiptMu.Lock()
		for id, early := range d.groupReceipts {
			if r.at.Sub(early[len(early)-1].at) > earlyReceipts {
				delete(d.groupReceipts, id)
			}
		}
		if d.groupReceipts == nil {
			d.groupReceipts = map[string][]groupReceipt{}
		}
		d.groupReceipts[id] = append(d.groupReceipts[id], r)
		d.receiptMu.Unlock()
		d.storeGroupReceipt(ctx, id, r) // the message may have been stored just now
	}
}

// storeGroupReceipt reports whether the message is being followed.
func (d *device) storeGroupReceipt(ctx context.Context, id string, r groupReceipt) bool {
	level, known, err := d.mgr.setGroupReceipt(ctx, d.number(), id, r)
	if err != nil {
		slog.Warn("storing a receipt failed", "device", d.number(), "id", id, "err", err)
	}
	if level >= receiptDelivered {
		d.storeReceipt(ctx, id, level)
	}
	return known || err != nil
}

func (m *Manager) addGroupReceipts(ctx context.Context, deviceID, id string, sent time.Time, members []string) error {
	if len(members) == 0 {
		return nil
	}
	m.history.writeMu.Lock()
	defer m.history.writeMu.Unlock()
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for some := range slices.Chunk(members, 200) {
		args := make([]any, 0, 4*len(some))
		for _, member := range some {
			args = append(args, deviceID, id, member, sent.Unix())
		}
		if _, err := tx.ExecContext(ctx, db.sql(`INSERT INTO relix_group_receipts (device_id, id, member, sent, level) VALUES `+
			strings.TrimSuffix(strings.Repeat(`(?, ?, ?, ?, 0),`, len(some)), ",")+` ON CONFLICT (device_id, id, member) DO NOTHING`), args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// setGroupReceipt returns how far the message got for the whole group, and whether it is followed.
func (m *Manager) setGroupReceipt(ctx context.Context, deviceID, id string, r groupReceipt) (level int, known bool, err error) {
	m.history.writeMu.Lock()
	defer m.history.writeMu.Unlock()
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	delivered, read := receiptTimes(r.level, r.sent)
	args := []any{r.level, r.level, delivered, read, deviceID, id}
	for _, member := range r.members {
		args = append(args, member)
	}
	if _, err := db.ExecContext(ctx, db.sql(`UPDATE relix_group_receipts SET
			level = CASE WHEN level < ? THEN ? ELSE level END,
			delivered_at = CASE WHEN delivered_at = 0 THEN ? ELSE delivered_at END,
			read_at = CASE WHEN read_at = 0 THEN ? ELSE read_at END
		WHERE device_id = ? AND id = ? AND member IN (?`+strings.Repeat(`, ?`, len(r.members)-1)+`)`), args...); err != nil {
		return 0, false, err
	}
	var lowest sql.NullInt64
	err = db.QueryRowContext(ctx, db.sql(`SELECT MIN(level) FROM relix_group_receipts WHERE device_id = ? AND id = ?`), deviceID, id).Scan(&lowest)
	return int(lowest.Int64), lowest.Valid, err
}

// cleanGroupReceipts removes what is no longer needed. The caller must hold history.mu.
func (m *Manager) cleanGroupReceipts(ctx context.Context) {
	db := m.history.db
	if _, err := db.ExecContext(ctx, db.sql(`DELETE FROM relix_group_receipts WHERE sent < ? OR NOT EXISTS (
		SELECT 1 FROM relix_messages m WHERE m.device_id = relix_group_receipts.device_id AND m.id = relix_group_receipts.id)`),
		time.Now().AddDate(0, 0, -receiptDays).Unix()); err != nil && ctx.Err() == nil {
		slog.Warn("deleting old receipts failed", "err", err)
	}
}
