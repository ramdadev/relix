package whatsapp

import (
	"context"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

func testReplies(t *testing.T, m *Manager) {
	d := linkedDevice(m)
	defer delete(m.linked, ownNumber)
	person := types.NewJID("628555005", types.DefaultUserServer)
	defer m.deleteMessages(t.Context(), ownNumber, `chat = ?`, person.String())
	d.handleEvent(incoming("RP1", person, person, time.Now(), textMessage("which one?")))
	d.upload = func(context.Context, []byte, whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		return whatsmeow.UploadResponse{URL: "https://file"}, nil
	}
	var last *waE2E.Message
	d.transmit = func(_ context.Context, _ types.JID, msg *waE2E.Message) (whatsmeow.SendResponse, error) {
		last = msg
		return whatsmeow.SendResponse{ID: "RP2", Timestamp: time.Now()}, nil
	}
	to, file := person.User, []byte("file")
	for kind, send := range map[string]func(context.Context) (string, error){
		"text": func(ctx context.Context) (string, error) { return m.SendText(ctx, ownNumber, to, "this", "", "") },
		"image": func(ctx context.Context) (string, error) {
			return m.SendMediaData(ctx, ownNumber, to, file, "image/png", "", "")
		},
		"video": func(ctx context.Context) (string, error) {
			return m.SendMediaData(ctx, ownNumber, to, file, "video/mp4", "", "")
		},
		"audio": func(ctx context.Context) (string, error) {
			return m.SendAudioData(ctx, ownNumber, to, file, "audio/ogg", true)
		},
		"document": func(ctx context.Context) (string, error) {
			return m.SendDocumentData(ctx, ownNumber, to, file, "", "a.pdf", "")
		},
		"sticker":  func(ctx context.Context) (string, error) { return m.SendSticker(ctx, ownNumber, to, file) },
		"location": func(ctx context.Context) (string, error) { return m.SendLocation(ctx, ownNumber, to, 1, 2, "", "") },
		"contact":  func(ctx context.Context) (string, error) { return m.SendContact(ctx, ownNumber, to, "Ani", "628") },
		"poll": func(ctx context.Context) (string, error) {
			return m.SendPoll(ctx, ownNumber, to, "Which?", []string{"a", "b"}, 1)
		},
	} {
		if _, err := send(WithQuote(t.Context(), "RP1", "")); err != nil {
			t.Fatal(kind, err)
		}
		got, _, _, reply := describe(last)
		if got != kind || reply.GetStanzaID() != "RP1" || reply.GetParticipant() != person.String() || reply.GetQuotedMessage().GetConversation() != "which one?" {
			t.Errorf("%s as a reply = %s, %v", kind, got, reply)
		}
		if _, err := send(WithQuote(t.Context(), "", "")); err != nil {
			t.Fatal(kind, err)
		}
		if _, _, _, reply := describe(last); reply.GetStanzaID() != "" {
			t.Errorf("%s became a reply by itself: %v", kind, reply)
		}
	}
}
