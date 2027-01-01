package whatsapp

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// phoneHistoryPage is how many messages the phone is asked for at a time; WhatsApp recommends 50.
const phoneHistoryPage = 50

// Phones send older messages later on only to devices that asked for the full history when they
// were linked, and only from before a message that came with it.
func init() {
	store.DeviceProps.RequireFullSync = proto.Bool(true)
	store.DeviceProps.Os = proto.String("Relix") // the name under Linked devices on the phone
}

// number is the phone number messages are stored under. Unlike id it is right from the moment
// the phone is linked, which is when its history arrives.
func (d *device) number() string {
	if d.wac != nil && d.wac.Store.ID != nil {
		return d.wac.Store.ID.User
	}
	return d.id
}

// isOwn reports whether an address is this device's own number or hidden ID.
func (d *device) isOwn(jid types.JID) bool {
	switch jid.Server {
	case types.DefaultUserServer:
		return jid.User == d.number()
	case types.HiddenUserServer:
		return d.wac != nil && jid.User == d.wac.Store.LID.User
	}
	return false
}

// send sends a message and stores it. Everything Relix sends goes through here.
func (d *device) send(ctx context.Context, to types.JID, msg *waE2E.Message) (whatsmeow.SendResponse, error) {
	d.addQuote(ctx, to, msg)
	resp, err := d.transmit(ctx, to, msg)
	if err != nil {
		return resp, err
	}
	evt := &events.Message{
		RawMessage: proto.CloneOf(msg),
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat:     to.ToNonAD(),
				Sender:   types.NewJID(d.number(), types.DefaultUserServer),
				IsFromMe: true,
				IsGroup:  to.Server == types.GroupServer,
			},
			ID:        resp.ID,
			Timestamp: resp.Timestamp,
		},
	}
	if evt.Info.Timestamp.IsZero() {
		evt.Info.Timestamp = time.Now()
	}
	evt.UnwrapRaw()
	// Reactions, edits, deletions, pins and statuses aren't messages to someone.
	if kind, _, _, _ := describe(evt.Message); kind != "" && to != types.StatusBroadcastJID {
		metricMessagesSent.WithLabelValues(d.id).Inc()
	}
	// The message is out, so storing it must finish even if the caller has gone.
	d.record(context.WithoutCancel(ctx), evt)
	if ctx.Value(fromChatwoot{}) == nil {
		d.toChatwoot(evt, false)
	}
	return resp, nil
}

// lookup returns a message as WhatsApp delivered it, or nil when it isn't known.
func (d *device) lookup(id string) *events.Message {
	d.msgMu.RLock()
	evt := d.msgCache[id]
	d.msgMu.RUnlock()
	if evt == nil && d.mgr != nil {
		evt = d.mgr.originalMessage(d.number(), id)
	}
	return evt
}

// chatAddress returns the chat a message is stored under, or false when it doesn't belong in
// the inbox: channels, one's own broadcast lists and what others post as their status. One's own
// status updates are stored, but Chats leaves them out.
func (d *device) chatAddress(info *types.MessageInfo) (types.JID, bool) {
	chat, alt := info.Chat, info.SenderAlt
	if chat == types.StatusBroadcastJID {
		return chat, info.IsFromMe
	}
	if info.IsFromMe {
		alt = info.RecipientAlt
	} else if info.IsIncomingBroadcast() {
		chat = info.Sender // the phone shows these in the private chat too
	}
	switch chat.Server {
	case types.DefaultUserServer, types.HiddenUserServer, types.GroupServer:
		return d.phoneJID(chat, alt), true
	}
	return types.EmptyJID, false
}

func (d *device) senderAddress(info *types.MessageInfo) types.JID {
	if info.IsFromMe {
		return types.NewJID(d.number(), types.DefaultUserServer)
	}
	return d.phoneJID(info.Sender, info.SenderAlt)
}

// record stores a new message, or applies a reaction, edit, deletion or pin to a stored one.
func (d *device) record(ctx context.Context, evt *events.Message) {
	if d.mgr == nil {
		return
	}
	chat, ok := d.chatAddress(&evt.Info)
	if !ok {
		return
	}
	msg, err := d.decryptEdit(ctx, evt)
	if err != nil {
		slog.Warn("reading an edit failed", "device", d.number(), "id", evt.Info.ID, "err", err)
		return
	}
	change, ok := d.changeEvent(ctx, chat, evt, msg)
	if err := d.recordIn(ctx, chat.String(), evt, msg); err != nil {
		slog.Warn("storing a message failed", "device", d.number(), "id", evt.Info.ID, "err", err)
	}
	d.applyEarlyReceipt(ctx, evt.Info.ID)
	d.followGroupMessage(ctx, evt)
	if s := msg.GetStickerMessage(); s != nil && evt.Info.IsFromMe && chat != types.StatusBroadcastJID {
		d.stickerUsed(ctx, s, evt.Info.Timestamp)
		d.mgr.pruneStickers(ctx, d.number())
		d.loadStickers(false)
	}
	if ok {
		d.emit(change)
	}
}

// decryptEdit returns the content of a message. Edits can be encrypted once more.
func (d *device) decryptEdit(ctx context.Context, evt *events.Message) (*waE2E.Message, error) {
	msg := evt.Message
	if secret := msg.GetSecretEncryptedMessage(); secret.GetSecretEncType() == waE2E.SecretEncryptedMessage_MESSAGE_EDIT {
		edit, err := d.wac.DecryptSecretEncryptedMessage(ctx, evt)
		if err != nil {
			return nil, fmt.Errorf("decrypt edit: %w", err)
		}
		msg = edit
		if inner := msg.GetEditedMessage().GetMessage(); inner != nil {
			msg = inner
		}
		if msg.GetProtocolMessage() == nil {
			msg = &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
				Type: waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(), Key: secret.GetTargetMessageKey(), EditedMessage: msg,
			}}
		}
	}
	return msg, nil
}

func (d *device) recordIn(ctx context.Context, chat string, evt *events.Message, msg *waE2E.Message) error {
	id := d.number()
	sender := d.senderAddress(&evt.Info).String()

	if r := msg.GetReactionMessage(); r != nil {
		return d.mgr.setReaction(ctx, id, chat, r.GetKey().GetID(), sender, r.GetText())
	}
	if p := msg.GetPinInChatMessage(); p != nil {
		pinned := p.GetType() == waE2E.PinInChatMessage_PIN_FOR_ALL
		return d.mgr.updateMessage(ctx, id, p.GetKey().GetID(), `pinned = ?`, []any{flag(pinned)}, `chat = ? AND revoked = 0`, chat)
	}
	if p := msg.GetProtocolMessage(); p != nil {
		// Others can only change what they wrote themselves, except for admins deleting messages.
		condition, args := `chat = ? AND from_me = 0 AND (sender = ? OR raw_sender = ?)`, []any{chat, sender, evt.Info.Sender.ToNonAD().String()}
		if evt.Info.IsFromMe || evt.Info.Edit == types.EditAttributeAdminRevoke {
			condition, args = `chat = ?`, []any{chat}
		}
		switch p.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			return d.revoked(ctx, p.GetKey().GetID(), condition, args...)
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			return d.edited(ctx, p.GetKey().GetID(), p.GetEditedMessage(), condition+` AND revoked = 0`, args...)
		}
		return nil
	}

	s, ok := d.storedMessage(chat, evt)
	if !ok {
		return nil
	}
	s.unread = !evt.Info.IsFromMe
	if evt.Info.DeviceSentMeta != nil { // written on the phone, so the chat was open there
		if err := d.mgr.MarkChatRead(ctx, id, chat); err != nil {
			return err
		}
	}
	return d.mgr.addMessage(ctx, id, s)
}

func (d *device) revoked(ctx context.Context, id, condition string, args ...any) error {
	d.msgMu.Lock()
	delete(d.msgCache, id)
	d.msgMu.Unlock()
	return d.mgr.updateMessage(ctx, d.number(), id,
		`revoked = 1, text = '', mime = '', quoted = '', reactions = '', starred = 0, pinned = 0, raw = NULL`, nil, condition, args...)
}

func (d *device) edited(ctx context.Context, id string, msg *waE2E.Message, condition string, args ...any) error {
	kind, text, _, _ := describe(msg)
	if text == "" {
		return nil
	}
	assignments, values := `edited = 1, text = ?`, []any{d.mgr.vault.seal(strings.ReplaceAll(text, "\x00", ""), d.number(), id, "text")}
	if kind == "text" { // an edited caption comes without what is needed to download the file
		raw, err := proto.Marshal(msg)
		if err != nil {
			return err
		}
		assignments, values = assignments+`, raw = ?`, append(values, d.mgr.vault.sealBytes(raw, d.number(), id, "raw"))
		condition += ` AND type = 'text'`
	}
	return d.mgr.updateMessage(ctx, d.number(), id, assignments, values, condition, args...)
}

// storedMessage turns a message with content into what is stored.
func (d *device) storedMessage(chat string, evt *events.Message) (storedMessage, bool) {
	kind, text, mime, reply := describe(evt.Message)
	if kind == "" || (kind == "text" && text == "") || evt.Info.ID == "" {
		return storedMessage{}, false
	}
	s := storedMessage{
		Message: Message{
			ID:         evt.Info.ID,
			Chat:       chat,
			Sender:     d.senderAddress(&evt.Info).String(),
			SenderName: evt.Info.PushName,
			FromMe:     evt.Info.IsFromMe,
			Type:       kind,
			Text:       text,
			MediaMime:  mime,
			Edited:     evt.IsEdit,
			Time:       evt.Info.Timestamp,
		},
		rawChat:   evt.Info.Chat.ToNonAD(),
		rawSender: evt.Info.Sender.ToNonAD(),
		raw:       evt.Message,
		receipt:   firstReceipt(chat, evt.Info.IsFromMe, waWeb.WebMessageInfo_SERVER_ACK), // or it wouldn't be here
	}
	if s.FromMe {
		s.SenderName = ""
	}
	if quoted := reply.GetQuotedMessage(); quoted != nil {
		quotedKind, quotedText, _, _ := describe(quoted)
		s.Quoted = cmp.Or(quotedText, quotedKind)
	}
	if seconds := reply.GetExpiration(); seconds > 0 {
		s.expires = evt.Info.Timestamp.Unix() + int64(seconds)
	}
	if chat == types.StatusBroadcastJID.String() {
		s.expires = evt.Info.Timestamp.Add(statusLifetime).Unix()
	}
	if evt.IsViewOnce {
		s.Text, s.raw = "", nil // meant to be seen once
	}
	return s, true
}

var vcardNumber = regexp.MustCompile(`waid=(\d+)`)

func contactText(c *waE2E.ContactMessage) string {
	if number := vcardNumber.FindStringSubmatch(c.GetVcard()); number != nil {
		return joinLines(c.GetDisplayName(), "+"+number[1])
	}
	return c.GetDisplayName()
}

func joinLines(lines ...string) string {
	return strings.Join(slices.DeleteFunc(lines, func(s string) bool { return s == "" }), "\n")
}

// describe returns what kind of message this is, its text or caption, the type of the attached
// file, and the reply information. The kind is empty for messages without content of their own.
func describe(msg *waE2E.Message) (kind, text, mime string, reply *waE2E.ContextInfo) {
	if text := msg.GetConversation(); text != "" {
		return "text", text, "", nil
	}
	if m := msg.GetExtendedTextMessage(); m != nil {
		return "text", m.GetText(), "", m.GetContextInfo()
	}
	if m := msg.GetImageMessage(); m != nil {
		return "image", m.GetCaption(), m.GetMimetype(), m.GetContextInfo()
	}
	if m := cmp.Or(msg.GetVideoMessage(), msg.GetPtvMessage()); m != nil {
		return "video", m.GetCaption(), m.GetMimetype(), m.GetContextInfo()
	}
	if m := msg.GetAudioMessage(); m != nil {
		return "audio", "", m.GetMimetype(), m.GetContextInfo()
	}
	if m := msg.GetDocumentMessage(); m != nil {
		return "document", cmp.Or(m.GetCaption(), m.GetFileName()), m.GetMimetype(), m.GetContextInfo()
	}
	if m := msg.GetStickerMessage(); m != nil {
		return "sticker", "", m.GetMimetype(), m.GetContextInfo()
	}
	if m := msg.GetLocationMessage(); m != nil {
		return "location", joinLines(m.GetName(), m.GetAddress(), coordinates(m.GetDegreesLatitude(), m.GetDegreesLongitude())), "", m.GetContextInfo()
	}
	if m := msg.GetLiveLocationMessage(); m != nil {
		return "location", joinLines(m.GetCaption(), coordinates(m.GetDegreesLatitude(), m.GetDegreesLongitude())), "", m.GetContextInfo()
	}
	if m := msg.GetContactMessage(); m != nil {
		return "contact", contactText(m), "", m.GetContextInfo()
	}
	if m := msg.GetContactsArrayMessage(); m != nil {
		lines := make([]string, len(m.GetContacts()))
		for i, c := range m.GetContacts() {
			lines[i] = contactText(c)
		}
		return "contact", joinLines(lines...), "", m.GetContextInfo()
	}
	if m := pollContent(msg); m != nil {
		lines := []string{m.GetName()}
		for _, option := range m.GetOptions() {
			lines = append(lines, "- "+option.GetOptionName())
		}
		return "poll", joinLines(lines...), "", m.GetContextInfo()
	}
	if m := msg.GetButtonsMessage(); m != nil {
		return "text", joinLines(m.GetContentText(), m.GetFooterText()), "", m.GetContextInfo()
	}
	if m := msg.GetListMessage(); m != nil {
		return "text", joinLines(m.GetTitle(), m.GetDescription(), m.GetFooterText()), "", m.GetContextInfo()
	}
	if m := msg.GetInteractiveMessage(); m != nil {
		if text := joinLines(m.GetBody().GetText(), m.GetFooter().GetText()); text != "" {
			return "text", text, "", m.GetContextInfo()
		}
	}
	if m := msg.GetButtonsResponseMessage(); m != nil {
		return "text", m.GetSelectedDisplayText(), "", m.GetContextInfo()
	}
	if m := msg.GetTemplateButtonReplyMessage(); m != nil {
		return "text", m.GetSelectedDisplayText(), "", m.GetContextInfo()
	}
	if m := msg.GetListResponseMessage(); m != nil {
		return "text", m.GetTitle(), "", m.GetContextInfo()
	}
	if m := msg.GetInteractiveResponseMessage(); m != nil {
		return "text", m.GetBody().GetText(), "", m.GetContextInfo()
	}
	if m := msg.GetGroupInviteMessage(); m != nil {
		return "text", joinLines(m.GetGroupName(), m.GetCaption()), "", m.GetContextInfo()
	}
	return "", "", "", nil
}

// pollContent returns the poll in a message, or nil.
func pollContent(msg *waE2E.Message) *waE2E.PollCreationMessage {
	return cmp.Or(msg.GetPollCreationMessage(), msg.GetPollCreationMessageV2(), msg.GetPollCreationMessageV3(),
		msg.GetPollCreationMessageV5(), msg.GetPollCreationMessageV6(), msg.GetPollCreationMessageV4().GetMessage().GetPollCreationMessage())
}

func coordinates(lat, lng float64) string { return fmt.Sprintf("%.6f, %.6f", lat, lng) }

// handleHistoryEvent follows what happens to messages on the phone.
func (d *device) handleHistoryEvent(evt any) {
	if d.mgr == nil {
		return
	}
	ctx, id := context.Background(), d.number()
	var err error
	switch v := evt.(type) {
	case *events.HistorySync:
		d.importHistory(ctx, v.Data, v.Notification.GetPeerDataRequestSessionID())
		d.recentStickers(ctx, v.Data.GetRecentStickers())
	case *events.AppState:
		if favoriteID(v) != "" {
			d.favoriteChanged(ctx, v)
			d.loadStickers(false)
		}
	case *events.Receipt:
		d.receiptToInbox(ctx, v)
		if v.IsFromMe && (v.Type == types.ReceiptTypeRead || v.Type == types.ReceiptTypeReadSelf) {
			err = d.mgr.MarkChatRead(ctx, id, d.phoneJID(v.Chat, v.RecipientAlt).String())
		}
	case *events.MarkChatAsRead:
		if v.Action.GetRead() && !v.FromFullSync {
			err = d.mgr.MarkChatRead(ctx, id, d.phoneJID(v.JID, types.EmptyJID).String())
		}
	case *events.Star:
		err = d.mgr.updateMessage(ctx, id, v.MessageID, `starred = ?`, []any{flag(v.Action.GetStarred())}, `revoked = 0`)
	case *events.DeleteForMe:
		d.mgr.deleteMessages(ctx, id, `id = ?`, v.MessageID)
	case *events.Pin:
		err = d.placeChanged(ctx, v.JID, proto.Bool(v.Action.GetPinned()), nil)
	case *events.Archive:
		err = d.placeChanged(ctx, v.JID, nil, proto.Bool(v.Action.GetArchived()))
	case *events.Mute:
		err = d.muteChanged(ctx, v.JID)
	case *events.AppStateSyncComplete:
		if v.Name == appstate.WAPatchRegularLow || v.Name == appstate.WAPatchRegularHigh { // pinned, archived and muted chats, after linking
			d.mgr.announce("chats", id, nil)
		}
	case *events.Picture:
		for _, jid := range []types.JID{v.JID.ToNonAD(), d.phoneJID(v.JID, types.EmptyJID)} {
			d.mgr.photos.forget(photoKey{id, jid.String()})
		}
	case *events.ClearChat:
		d.deleteChat(ctx, v.JID, v.Timestamp)
	case *events.DeleteChat:
		d.deleteChat(ctx, v.JID, v.Timestamp)
	}
	if err != nil {
		slog.Warn("updating stored messages failed", "device", id, "err", err)
	}
}

// deleteChat removes a chat up to the moment it was deleted on the phone, which can be long ago
// when the phone sends its whole state again.
func (d *device) deleteChat(ctx context.Context, chat types.JID, at time.Time) {
	d.mgr.deleteMessages(ctx, d.number(), `chat = ? AND pos < ?`, d.phoneJID(chat, types.EmptyJID).String(), (at.Unix()+1)*posPerSecond)
}

// importHistory stores the messages the phone sends after linking, or when asked for older ones.
func (d *device) importHistory(ctx context.Context, data *waHistorySync.HistorySync, requestID string) {
	id := d.number()
	chats, total, received, status := []string{}, 0, 0, ""
	for _, conversation := range data.GetConversations() {
		chat, messages := d.conversation(ctx, conversation)
		if chat == "" {
			continue
		}
		added, err := d.mgr.importMessages(ctx, id, messages)
		if err != nil {
			slog.Warn("storing the phone's history failed", "device", id, "chat", chat, "err", err)
		}
		chats, total, received = append(chats, chat), total+added, received+len(conversation.GetMessages())
		if conversation.EndOfHistoryTransferType != nil {
			status = historyStatus[conversation.GetEndOfHistoryTransferType()]
		}
	}
	if total > 0 {
		slog.Info("stored messages from the phone", "device", id, "chats", len(chats), "messages", total)
		d.mgr.announce("chats", id, nil)
	}
	if data.GetSyncType() == waHistorySync.HistorySync_ON_DEMAND {
		// Without chat content, this tells why nothing came.
		slog.Info("the phone answered a request for older messages", "device", id, "chats", len(chats), "received", received, "new", total, "status", status)
		request, known := d.answered(requestID, chats)
		if known && total == 0 && len(request.next) > 0 {
			err := d.askHistory(ctx, request.chat, request.next)
			if err == nil {
				return // the answer to this one counts
			}
			slog.Warn("asking the phone again failed", "device", id, "err", err)
		}
		if known && len(chats) == 0 {
			chats = append(chats, request.chat)
		}
		d.mgr.announce("history", id, map[string]any{"chats": chats, "added": total, "status": status})
	}
}

// conversation returns the messages of one chat from the phone, the oldest first.
func (d *device) conversation(ctx context.Context, c *waHistorySync.Conversation) (string, []storedMessage) {
	jid, err := types.ParseJID(c.GetID())
	if err != nil {
		return "", nil
	}
	alt, _ := types.ParseJID(c.GetPnJID())
	chat, ok := d.chatAddress(&types.MessageInfo{MessageSource: types.MessageSource{Chat: jid, Sender: jid, SenderAlt: alt}})
	if !ok {
		return "", nil
	}
	names := map[string]string{}
	messages := make([]storedMessage, 0, len(c.GetMessages()))
	for _, m := range slices.Backward(c.GetMessages()) { // sent newest first
		web := m.GetMessage()
		evt, err := d.wac.ParseWebMessage(jid, web)
		if err != nil {
			continue
		}
		if jid.Server != types.GroupServer {
			evt.Info.SenderAlt = alt
		}
		s, ok := d.storedMessage(chat.String(), evt)
		if !ok {
			continue
		}
		if s.SenderName == "" && !s.FromMe {
			name, known := names[s.Sender]
			if !known {
				name = d.contactName(ctx, s.Sender)
				names[s.Sender] = name
			}
			s.SenderName = name
		}
		s.Starred = web.GetStarred()
		s.receipt = firstReceipt(s.Chat, s.FromMe, web.GetStatus())
		for _, r := range web.GetReactions() {
			if r.GetText() == "" {
				continue
			}
			from := chat
			if r.GetKey().GetFromMe() {
				from = types.NewJID(d.number(), types.DefaultUserServer)
			} else if participant, err := types.ParseJID(r.GetKey().GetParticipant()); err == nil && !participant.IsEmpty() {
				from = d.phoneJID(participant, types.EmptyJID)
			}
			s.Reactions = append(s.Reactions, Reaction{Sender: from.String(), Emoji: r.GetText()})
		}
		messages = append(messages, s)
	}
	slices.SortStableFunc(messages, func(a, b storedMessage) int { return cmp.Compare(a.Time.Unix(), b.Time.Unix()) })
	return chat.String(), messages
}

// RequestHistory asks the phone for messages older than the oldest stored one. The phone answers
// later, if it is online; a "history" event on the WebSocket tells when.
func (m *Manager) RequestHistory(ctx context.Context, deviceID, chat string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	oldest := m.loadOriginal(`chat = ? AND raw_chat NOT LIKE '%@broadcast' ORDER BY pos LIMIT 1`, deviceID, parseJID(chat).String())
	if oldest == nil {
		return ErrNoOldestMessage
	}
	if !d.wac.IsLoggedIn() {
		return ErrOffline
	}
	return d.askHistory(ctx, parseJID(chat).String(), d.historyAddresses(ctx, oldest.Info))
}

// historyStatus is what the phone says about the messages it has left.
var historyStatus = map[waHistorySync.Conversation_EndOfHistoryTransferType]string{
	waHistorySync.Conversation_COMPLETE_BUT_MORE_MESSAGES_REMAIN_ON_PRIMARY:                   "more",
	waHistorySync.Conversation_COMPLETE_AND_NO_MORE_MESSAGE_REMAIN_ON_PRIMARY:                 "end",
	waHistorySync.Conversation_COMPLETE_ON_DEMAND_SYNC_BUT_MORE_MSG_REMAIN_ON_PRIMARY:         "more",
	waHistorySync.Conversation_COMPLETE_ON_DEMAND_SYNC_WITH_MORE_MSG_ON_PRIMARY_BUT_NO_ACCESS: "no_access",
}

// historyRetry is how long the phone gets before it is asked under the chat's other address.
const historyRetry = 20 * time.Second

type historyRequest struct {
	chat string
	next []types.MessageInfo // the same message under the addresses not tried yet
}

// historyAddresses returns a message under each address the phone may keep the chat by. The hidden
// ID comes first, because phones are moving to it, while Relix sends to the number.
func (d *device) historyAddresses(ctx context.Context, oldest types.MessageInfo) []types.MessageInfo {
	addresses := []types.MessageInfo{oldest}
	other := types.EmptyJID
	switch oldest.Chat.Server {
	case types.DefaultUserServer:
		other, _ = d.wac.Store.LIDs.GetLIDForPN(ctx, oldest.Chat)
	case types.HiddenUserServer:
		other, _ = d.wac.Store.LIDs.GetPNForLID(ctx, oldest.Chat)
	}
	if !other.IsEmpty() {
		alternative := oldest
		alternative.Chat = other.ToNonAD()
		addresses = append(addresses, alternative)
		if alternative.Chat.Server == types.HiddenUserServer {
			slices.Reverse(addresses)
		}
	}
	return addresses
}

// askHistory asks for the messages before the first of these, and keeps the others for when nothing comes.
func (d *device) askHistory(ctx context.Context, chat string, addresses []types.MessageInfo) error {
	d.askMu.Lock() // the answer has to wait until the request is known
	defer d.askMu.Unlock()
	requestID, err := d.askPhone(ctx, &addresses[0])
	if err != nil {
		return err
	}
	slog.Info("asked the phone for older messages", "device", d.number(), "address", addresses[0].Chat.Server)
	if d.asked == nil {
		d.asked = map[string]historyRequest{}
	}
	d.asked[requestID] = historyRequest{chat, addresses[1:]}
	time.AfterFunc(historyRetry, func() {
		request, waiting := d.answered(requestID, nil)
		if waiting && len(request.next) > 0 {
			if err := d.askHistory(context.WithoutCancel(ctx), request.chat, request.next); err != nil {
				slog.Warn("asking the phone again failed", "device", d.number(), "err", err)
			}
		}
	})
	return nil
}

// answered takes the request that an answer belongs to off the list: by its ID, or else by the chat.
func (d *device) answered(requestID string, chats []string) (historyRequest, bool) {
	d.askMu.Lock()
	defer d.askMu.Unlock()
	request, ok := d.asked[requestID]
	if !ok && requestID == "" {
		for id, r := range d.asked {
			if slices.Contains(chats, r.chat) || (len(chats) == 0 && len(d.asked) == 1) {
				requestID, request, ok = id, r, true
				break
			}
		}
	}
	delete(d.asked, requestID)
	return request, ok
}
