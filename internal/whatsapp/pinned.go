package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// How many chats WhatsApp lets people pin, without and with WhatsApp Plus.
const (
	maxPinned     = 3
	maxPinnedPlus = 20
)

// These explain why a chat can't be pinned, archived or deleted.
var (
	ErrOffline       = errors.New("this number is not connected")
	ErrTooManyPinned = errors.New("WhatsApp allows no more pinned chats; unpin one first")
	ErrPinArchived   = errors.New("a chat can't be both pinned and archived")
	ErrNotPinnable   = errors.New("only private chats and groups can be pinned, archived or deleted")
	ErrChatNotFound  = errors.New("this chat has no saved messages")
)

// ChatPlace is where WhatsApp shows a chat. The phone and Relix keep it the same.
type ChatPlace struct {
	Pinned   bool `json:"pinned"`
	Archived bool `json:"archived"`
	Muted    bool `json:"muted"` // only follows the phone
}

// chatPlaces returns the pinned and archived chats. whatsmeow keeps these up to date, from the
// moment a number is linked.
func (m *Manager) chatPlaces(ctx context.Context, d *device) (map[string]ChatPlace, error) {
	if d.wac.Store.ID == nil {
		return nil, nil
	}
	rows, err := m.db.QueryContext(ctx, m.rewrite(`SELECT chat_jid, pinned, archived, muted_until FROM whatsmeow_chat_settings WHERE our_jid = ?`), d.wac.Store.ID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stored := map[types.JID]ChatPlace{}
	for rows.Next() {
		var chat string
		var place ChatPlace
		var mutedUntil int64 // negative = always
		if err := rows.Scan(&chat, &place.Pinned, &place.Archived, &mutedUntil); err != nil {
			return nil, err
		}
		place.Muted = mutedUntil < 0 || mutedUntil > time.Now().Unix()
		if jid, err := types.ParseJID(chat); err == nil {
			stored[jid] = place
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	places := map[string]ChatPlace{}
	hiddenFirst := d.wac.Store.LIDMigrationTimestamp > 0
	for jid, place := range stored {
		chat := d.phoneJID(jid, types.EmptyJID).String()
		// A chat can be there under its number and its hidden ID. The one the phone uses counts.
		other, twice := places[chat]
		place.Muted = place.Muted || other.Muted
		if twice && (jid.Server == types.HiddenUserServer) != hiddenFirst {
			other.Muted = place.Muted
			places[chat] = other
			continue
		}
		place.Pinned = place.Pinned && !place.Archived
		places[chat] = place
	}
	return places, nil
}

// chatAddresses returns the chat, and its other address when both the number and hidden ID are known.
func (d *device) chatAddresses(ctx context.Context, chat types.JID) []types.JID {
	infos := d.historyAddresses(ctx, types.MessageInfo{MessageSource: types.MessageSource{Chat: chat}})
	addresses := make([]types.JID, len(infos))
	for i, info := range infos {
		addresses[i] = info.Chat
	}
	return addresses
}

// storePlace saves a change under each address of a chat, so an old one can't contradict it.
func (d *device) storePlace(ctx context.Context, chat types.JID, pinned, archived *bool) error {
	settings := d.wac.Store.ChatSettings
	if settings == nil {
		return nil
	}
	var errs []error
	for _, address := range d.chatAddresses(ctx, chat) {
		if pinned != nil {
			errs = append(errs, settings.PutPinned(ctx, address, *pinned))
		}
		if archived != nil {
			errs = append(errs, settings.PutArchived(ctx, address, *archived))
		}
	}
	return errors.Join(errs...)
}

// placeChanged follows a chat that was pinned or archived on the phone or another device.
func (d *device) placeChanged(ctx context.Context, chat types.JID, pinned, archived *bool) error {
	err := d.storePlace(ctx, chat, pinned, archived)
	d.mgr.announce("chats", d.number(), map[string]any{"changed": d.phoneJID(chat, types.EmptyJID).String()})
	return err
}

// muteChanged follows a chat that was muted or unmuted on the phone.
func (d *device) muteChanged(ctx context.Context, chat types.JID) error {
	settings := d.wac.Store.ChatSettings
	if settings == nil {
		return nil
	}
	stored, err := settings.GetChatSettings(ctx, chat) // whatsmeow has just changed it
	if err != nil {
		return err
	}
	for _, address := range d.chatAddresses(ctx, chat) {
		err = errors.Join(err, settings.PutMutedUntil(ctx, address, stored.MutedUntil))
	}
	d.mgr.announce("chats", d.number(), map[string]any{"changed": d.phoneJID(chat, types.EmptyJID).String()})
	return err
}

// PlaceChat pins or archives a chat, or undoes that, on WhatsApp. nil leaves it as it is. Like on
// the phone, archiving a chat unpins it. Pinning an archived chat takes it out of the archive.
func (m *Manager) PlaceChat(ctx context.Context, deviceID, chat string, pinned, archived *bool) (ChatPlace, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return ChatPlace{}, fmt.Errorf("device %q not found", deviceID)
	}
	d.placeMu.Lock()
	defer d.placeMu.Unlock()
	jid := d.phoneJID(parseJID(chat), types.EmptyJID)
	places, err := m.chatPlaces(ctx, d)
	if err != nil {
		return ChatPlace{}, err
	}
	before := places[jid.String()]
	after := before
	if pinned != nil {
		after.Pinned = *pinned
		if *pinned {
			after.Archived = false
		}
	}
	if archived != nil {
		after.Archived = *archived
		if *archived {
			if pinned != nil && *pinned {
				return before, ErrPinArchived
			}
			after.Pinned = false
		}
	}
	if after == before {
		return before, nil
	}
	if !placeable(jid) {
		return before, ErrNotPinnable
	}
	if after.Pinned && !before.Pinned {
		count := 0
		for _, place := range places {
			if place.Pinned {
				count++
			}
		}
		// Relix can't see who has WhatsApp Plus, except by a fourth chat pinned on the phone.
		if count == maxPinned || count >= maxPinnedPlus {
			return before, ErrTooManyPinned
		}
	}
	if !d.online() {
		return before, ErrOffline
	}

	var at time.Time
	last := m.loadOriginal(`chat = ? ORDER BY pos DESC LIMIT 1`, deviceID, jid.String())
	if last != nil {
		at = last.Info.Timestamp
	}
	patch := appstate.PatchInfo{Type: appstate.WAPatchRegularLow}
	// Phones differ in which address they keep a chat by, and ignore the other one.
	for _, address := range d.chatAddresses(ctx, jid) {
		if after.Archived != before.Archived {
			// This unpins too when archiving.
			patch.Mutations = append(patch.Mutations, appstate.BuildArchive(address, after.Archived, at, lastKey(address, last)).Mutations...)
		}
		if after.Pinned != before.Pinned && !after.Archived {
			patch.Mutations = append(patch.Mutations, appstate.BuildPin(address, after.Pinned).Mutations...)
		}
	}
	if err := d.changeState(ctx, patch); err != nil {
		return before, err
	}
	if err := d.placeChanged(context.WithoutCancel(ctx), jid, &after.Pinned, &after.Archived); err != nil {
		slog.Warn("storing where a chat is shown failed", "device", deviceID, "err", err)
	}
	return after, nil
}

// DeleteChat deletes a chat on this number's own WhatsApp, and its saved messages in Relix. The
// other person keeps theirs. The name and labels stay, for when the chat starts again.
func (m *Manager) DeleteChat(ctx context.Context, deviceID, chat string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	d.placeMu.Lock()
	defer d.placeMu.Unlock()
	jid := d.phoneJID(parseJID(chat), types.EmptyJID)
	if !placeable(jid) {
		return ErrNotPinnable
	}
	last := m.loadOriginal(`chat = ? ORDER BY pos DESC LIMIT 1`, deviceID, jid.String())
	if last == nil {
		return ErrChatNotFound
	}
	if !d.online() {
		return ErrOffline
	}
	at := last.Info.Timestamp
	patch := appstate.PatchInfo{Type: appstate.WAPatchRegularHigh}
	for _, address := range d.chatAddresses(ctx, jid) {
		patch.Mutations = append(patch.Mutations, appstate.BuildDeleteChat(address, at, lastKey(address, last), false).Mutations...)
	}
	if err := d.changeState(ctx, patch); err != nil {
		return err
	}

	// It is gone on the phone now, so finish here even when the caller left.
	ctx = context.WithoutCancel(ctx)
	if _, err := m.changeMessages(ctx, `DELETE FROM relix_messages WHERE device_id = ? AND chat = ? AND pos < ?`, deviceID, jid.String(), (at.Unix()+1)*posPerSecond); err != nil {
		return fmt.Errorf("the chat was deleted on WhatsApp, but not in Relix: %w", err)
	}
	// A chat that starts again is neither pinned nor archived.
	if err := d.storePlace(ctx, jid, proto.Bool(false), proto.Bool(false)); err != nil {
		slog.Warn("storing where a chat is shown failed", "device", deviceID, "err", err)
	}
	// In groups the AI keeps what it talked about with each member in memory.
	d.histMu.Lock()
	maps.DeleteFunc(d.history, func(key string, _ *chatHistory) bool { return strings.HasPrefix(key, jid.String()+"|") })
	d.histMu.Unlock()
	m.announce("chats", deviceID, nil)
	return nil
}

// placeable tells whether a chat is a private chat or group, and not such as status@broadcast.
func placeable(chat types.JID) bool {
	return chat.User != "" && strings.Trim(chat.User, "0123456789-") == ""
}

// lastKey names the last message of a chat, which tells the phone how far a change goes.
func lastKey(address types.JID, last *events.Message) *waCommon.MessageKey {
	if last == nil {
		return nil
	}
	key := &waCommon.MessageKey{RemoteJID: proto.String(address.String()), FromMe: proto.Bool(last.Info.IsFromMe), ID: proto.String(last.Info.ID)}
	if last.Info.IsGroup && !last.Info.IsFromMe {
		key.Participant = proto.String(last.Info.Sender.ToNonAD().String())
	}
	return key
}
