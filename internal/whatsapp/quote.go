package whatsapp

import (
	"context"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

type quoteKey struct{}

type quote struct{ id, sender string }

// WithQuote makes what is sent with this context a reply to a message. The sender is only needed
// for messages that Relix doesn't know.
func WithQuote(ctx context.Context, id, sender string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, quoteKey{}, quote{id, sender})
}

// addQuote turns a message into a reply when the context asks for that.
func (d *device) addQuote(ctx context.Context, to types.JID, msg *waE2E.Message) {
	q, ok := ctx.Value(quoteKey{}).(quote)
	if !ok {
		return
	}
	if text := msg.GetConversation(); text != "" { // has no place for it
		msg.Conversation, msg.ExtendedTextMessage = nil, &waE2E.ExtendedTextMessage{Text: &text}
	}
	var info **waE2E.ContextInfo
	switch {
	case msg.ExtendedTextMessage != nil:
		info = &msg.ExtendedTextMessage.ContextInfo
	case msg.ImageMessage != nil:
		info = &msg.ImageMessage.ContextInfo
	case msg.VideoMessage != nil:
		info = &msg.VideoMessage.ContextInfo
	case msg.AudioMessage != nil:
		info = &msg.AudioMessage.ContextInfo
	case msg.DocumentMessage != nil:
		info = &msg.DocumentMessage.ContextInfo
	case msg.StickerMessage != nil:
		info = &msg.StickerMessage.ContextInfo
	case msg.LocationMessage != nil:
		info = &msg.LocationMessage.ContextInfo
	case msg.ContactMessage != nil:
		info = &msg.ContactMessage.ContextInfo
	case msg.PollCreationMessage != nil:
		info = &msg.PollCreationMessage.ContextInfo
	default:
		return
	}
	if *info == nil {
		*info = &waE2E.ContextInfo{}
	}
	_, sender, _ := d.messageAddress(q.id, to.String(), q.sender)
	(*info).StanzaID = proto.String(q.id)
	(*info).Participant = proto.String(sender.String())
	(*info).QuotedMessage = d.quotedContent(q.id)
}

// quotedContent is what a reply shows of the message it answers: just the text, where there is one.
func (d *device) quotedContent(id string) *waE2E.Message {
	evt := d.lookup(id)
	if evt == nil {
		return &waE2E.Message{Conversation: proto.String("")}
	}
	if text := evt.Message.GetConversation(); text != "" {
		return &waE2E.Message{Conversation: proto.String(text)}
	}
	if m := evt.Message.GetExtendedTextMessage(); m != nil && m.Text != nil {
		return &waE2E.Message{Conversation: proto.String(m.GetText())}
	}
	return evt.Message
}
