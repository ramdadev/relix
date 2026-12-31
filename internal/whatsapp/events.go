package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// WebhookEvents are the events a webhook can get.
var WebhookEvents = []string{
	"message", "message_sent", "message_edited", "message_deleted", "reaction", "poll_vote", "receipt",
	"presence", "group", "call", "connection",
}

// defaultWebhookEvents are sent when none are chosen. Don't add to them: apps that never chose
// may take whatever arrives for an incoming message.
var defaultWebhookEvents = []string{"message", "presence"}

// emit sends an event to the WebSocket and, if it is switched on, to the webhook.
func (d *device) emit(p webhookPayload) {
	p.DeviceID = d.id
	if p.Time.IsZero() {
		p.Time = time.Now()
	}
	data, _ := json.Marshal(p)
	if d.broadcast != nil {
		d.broadcast(data)
	}
	if d.webhookURL() != "" {
		go d.postWebhook(p, data)
	}
}

// describeInto fills in the content of a message, and reports whether it has any.
func (p *webhookPayload) describeInto(msg *waE2E.Message) bool {
	kind, text, mime, reply := describe(msg)
	switch kind {
	case "":
		return false
	case "text":
		p.Message = text
	case "image", "video", "audio":
		p.MediaType, p.MediaMime, p.Caption = kind, mime, text
	case "document":
		p.MediaType, p.MediaMime, p.Caption = kind, mime, msg.GetDocumentMessage().GetCaption()
	default: // sticker, location, contact and poll
		p.MediaType, p.MediaMime, p.Message = kind, mime, text
	}
	p.QuotedID = reply.GetStanzaID()
	return kind != "text" || text != ""
}

// changeEvent returns the event for a message that was sent from this number, or that changes or
// answers another one. It has to run before the change is stored.
func (d *device) changeEvent(ctx context.Context, chat types.JID, evt *events.Message, msg *waE2E.Message) (webhookPayload, bool) {
	sender := d.senderAddress(&evt.Info)
	p := webhookPayload{
		From:     sender.User,
		Chat:     chat.String(),
		Sender:   sender.String(),
		PushName: evt.Info.PushName,
		IsGroup:  chat.Server == types.GroupServer,
		FromMe:   evt.Info.IsFromMe,
		Time:     evt.Info.Timestamp,
	}
	if chat == types.StatusBroadcastJID {
		return p, false
	}

	if r := msg.GetReactionMessage(); r != nil {
		emoji := r.GetText()
		p.Event, p.MessageID, p.Reaction = "reaction", r.GetKey().GetID(), &emoji
		return p, true
	}
	if vote := msg.GetPollUpdateMessage(); vote.GetVote() != nil {
		options, err := d.votedFor(ctx, evt)
		if err != nil {
			slog.Warn("reading a poll vote failed", "device", d.number(), "err", err)
			return p, false
		}
		p.Event, p.MessageID, p.Options = "poll_vote", vote.GetPollCreationMessageKey().GetID(), &options
		return p, true
	}
	if change := msg.GetProtocolMessage(); change != nil {
		p.MessageID = change.GetKey().GetID()
		switch change.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			p.Event = "message_deleted"
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			p.Event = "message_edited"
			if _, p.Message, _, _ = describe(change.GetEditedMessage()); p.Message == "" {
				return p, false
			}
		default:
			return p, false
		}
		return p, d.mayChange(chat, sender, evt, p.MessageID)
	}
	if evt.Info.IsFromMe {
		p.Event, p.MessageID = "message_sent", evt.Info.ID
		return p, p.describeInto(evt.Message)
	}
	return p, false
}

// mayChange tells whether an edit or deletion is allowed, as far as the message is known: others
// can only change what they wrote themselves, except for admins deleting messages.
func (d *device) mayChange(chat, sender types.JID, evt *events.Message, id string) bool {
	target := d.lookup(id)
	if target == nil || evt.Info.IsFromMe {
		return true
	}
	if in, _ := d.chatAddress(&target.Info); in != chat && target.Info.Chat.ToNonAD() != evt.Info.Chat.ToNonAD() {
		return false
	}
	return evt.Info.Edit == types.EditAttributeAdminRevoke || d.senderAddress(&target.Info) == sender ||
		target.Info.Sender.ToNonAD() == evt.Info.Sender.ToNonAD()
}

// votedFor returns the poll options someone chose. None means they took their vote back.
func (d *device) votedFor(ctx context.Context, evt *events.Message) ([]string, error) {
	id := evt.Message.GetPollUpdateMessage().GetPollCreationMessageKey().GetID()
	vote, err := d.wac.DecryptPollVote(ctx, evt)
	if err != nil {
		return nil, err
	}
	poll := d.lookup(id)
	if poll == nil && len(vote.GetSelectedOptions()) > 0 {
		return nil, errUnknownPoll
	}
	return chosenOptions(poll, vote), nil
}

var errUnknownPoll = errors.New("the poll is not stored here")

func chosenOptions(poll *events.Message, vote *waE2E.PollVoteMessage) []string {
	names := []string{}
	if poll == nil {
		return names
	}
	for _, option := range pollContent(poll.Message).GetOptions() {
		hash := whatsmeow.HashPollOptions([]string{option.GetOptionName()})[0]
		for _, chosen := range vote.GetSelectedOptions() {
			if bytes.Equal(hash, chosen) {
				names = append(names, option.GetOptionName())
			}
		}
	}
	return names
}

// handleOtherEvent passes on what isn't about the content of a message.
func (d *device) handleOtherEvent(evt any) {
	switch v := evt.(type) {
	case *events.Presence:
		available := !v.Unavailable
		d.emit(webhookPayload{Event: "presence", From: d.phoneJID(v.From, types.EmptyJID).User, Available: &available})

	case *events.Receipt:
		status := map[types.ReceiptType]string{
			types.ReceiptTypeDelivered: "delivered", types.ReceiptTypeRead: "read", types.ReceiptTypePlayed: "played",
		}[v.Type]
		if status != "" && !v.IsFromMe && len(v.MessageIDs) > 0 {
			d.emit(d.from(webhookPayload{Event: "receipt", Status: status, MessageIDs: v.MessageIDs, Time: v.Timestamp}, v.MessageSource))
		}

	case *events.JoinedGroup:
		p := webhookPayload{Event: "group", Action: "joined", Chat: v.JID.String(), IsGroup: true, Value: v.GroupInfo.Name}
		d.setSender(&p, v.Sender, v.SenderPN)
		d.emit(p)
	case *events.GroupInfo:
		for _, p := range d.groupChanges(v) {
			d.emit(p)
		}

	case *events.CallOffer:
		_, video := v.Data.GetOptionalChildByTag("video")
		d.emitCall(v.BasicCallMeta, "ringing", video, "")
	case *events.CallOfferNotice:
		d.emitCall(v.BasicCallMeta, "ringing", v.Media == "video", "")
	case *events.CallAccept:
		d.emitCall(v.BasicCallMeta, "accepted", false, "")
	case *events.CallReject:
		d.emitCall(v.BasicCallMeta, "rejected", false, "")
	case *events.CallTerminate:
		d.emitCall(v.BasicCallMeta, "ended", false, v.Reason)

	case *events.OfflineSyncPreview:
		slog.Info("WhatsApp has updates from while Relix was offline", "device", d.number(), "total", v.Total, "messages", v.Messages)
		d.missed.start(v.Total)
	case *events.OfflineSyncCompleted:
		slog.Info("received the updates from while Relix was offline", "device", d.number(), "total", v.Count)
	case *events.UndecryptableMessage:
		slog.Warn("a message can't be read yet; asked for it again", "device", d.number(), "id", v.Info.ID,
			"sent", v.Info.Timestamp, "missing", v.IsUnavailable, "type", v.UnavailableType)

	case *events.Connected:
		d.emitConnection("connected", "")
	case *events.Disconnected:
		d.emitConnection("disconnected", "")
	case *events.StreamReplaced:
		d.emitConnection("disconnected", "another program connected as this device")
	case *events.LoggedOut:
		d.connection.note("logged_out", "")
		d.emit(webhookPayload{Event: "connection", Status: "logged_out"})
	case *events.TemporaryBan:
		d.emitConnection("banned", v.String())
	}
}

// from fills in who did something in which chat.
func (d *device) from(p webhookPayload, source types.MessageSource) webhookPayload {
	sender := d.phoneJID(source.Sender, source.SenderAlt)
	chat := source.Chat.ToNonAD()
	if chat.Server == types.HiddenUserServer {
		chat = sender // a private chat
	}
	p.From, p.Sender = sender.User, sender.String()
	p.Chat, p.IsGroup = chat.String(), chat.Server == types.GroupServer
	return p
}

func (d *device) setSender(p *webhookPayload, sender, phone *types.JID) {
	if sender == nil {
		return
	}
	var alt types.JID
	if phone != nil {
		alt = *phone
	}
	jid := d.phoneJID(*sender, alt)
	p.From, p.Sender = jid.User, jid.String()
}

// groupChanges returns one event for each thing that changed.
func (d *device) groupChanges(v *events.GroupInfo) []webhookPayload {
	var changes []webhookPayload
	add := func(action, value string, people []types.JID) {
		p := webhookPayload{Event: "group", Action: action, Value: value, Chat: v.JID.String(), IsGroup: true, Time: v.Timestamp}
		for _, jid := range people {
			p.Participants = append(p.Participants, d.phoneJID(jid, types.EmptyJID).User)
		}
		d.setSender(&p, v.Sender, v.SenderPN)
		changes = append(changes, p)
	}
	for _, c := range []struct {
		action string
		people []types.JID
	}{{"member_joined", v.Join}, {"member_left", v.Leave}, {"promoted", v.Promote}, {"demoted", v.Demote}} {
		if len(c.people) > 0 {
			add(c.action, "", c.people)
		}
	}
	onOff := func(on bool) string {
		if on {
			return "on"
		}
		return "off"
	}
	if v.Name != nil {
		add("name", v.Name.Name, nil)
	}
	if v.Topic != nil {
		add("description", v.Topic.Topic, nil)
	}
	if v.Locked != nil {
		add("locked", onOff(v.Locked.IsLocked), nil)
	}
	if v.Announce != nil {
		add("announce_only", onOff(v.Announce.IsAnnounce), nil)
	}
	if v.MembershipApprovalMode != nil {
		add("join_approval", onOff(v.MembershipApprovalMode.IsJoinApprovalRequired), nil)
	}
	if v.Ephemeral != nil {
		add("disappearing", strconv.FormatUint(uint64(v.Ephemeral.DisappearingTimer), 10), nil)
	}
	if v.NewInviteLink != nil {
		add("invite_link", *v.NewInviteLink, nil)
	}
	if v.Delete != nil && v.Delete.Deleted {
		add("deleted", "", nil)
	}
	return changes
}

func (d *device) emitCall(call types.BasicCallMeta, status string, video bool, reason string) {
	who, alt := call.CallCreator, call.CallCreatorAlt
	if who.IsEmpty() {
		who, alt = call.From, types.EmptyJID
	}
	caller := d.phoneJID(who, alt)
	p := webhookPayload{
		Event: "call", Status: status, CallID: call.CallID, Video: video, Reason: reason,
		From: caller.User, Sender: caller.String(), Chat: caller.String(), Time: call.Timestamp,
	}
	if !call.GroupJID.IsEmpty() {
		p.Chat, p.IsGroup = call.GroupJID.String(), true
	}
	d.emit(p)
}

// emitConnection leaves out numbers that aren't linked yet: those only wait for a QR scan.
func (d *device) emitConnection(status, reason string) {
	d.connection.note(status, strings.TrimSpace(reason))
	if d.wac.Store.ID != nil {
		d.emit(webhookPayload{Event: "connection", Status: status, Reason: strings.TrimSpace(reason)})
	}
}
