package whatsapp

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/matramdans/relix/config"
	dto "github.com/prometheus/client_model/go"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func TestMessagesSentMetric(t *testing.T) {
	m := newAIManager(t, filepath.Join(t.TempDir(), "relix.db"), config.AIConfig{})
	d := linkedDevice(m)
	var fail error
	d.transmit = func(context.Context, types.JID, *waE2E.Message) (whatsmeow.SendResponse, error) {
		return whatsmeow.SendResponse{ID: "OUT"}, fail
	}
	count := func() float64 {
		var metric dto.Metric
		if err := metricMessagesSent.WithLabelValues(d.id).Write(&metric); err != nil {
			t.Fatal(err)
		}
		return metric.GetCounter().GetValue()
	}
	edit := &waE2E.Message{EditedMessage: &waE2E.FutureProofMessage{Message: protocol(waE2E.ProtocolMessage_MESSAGE_EDIT, "OUT", textMessage("new"))}}
	for _, test := range []struct {
		name string
		to   types.JID
		msg  *waE2E.Message
		fail error
		want float64
	}{
		{"text", budi, textMessage("hi"), nil, 1},
		{"video", budi, &waE2E.Message{VideoMessage: &waE2E.VideoMessage{}}, nil, 1},
		{"sticker", budi, &waE2E.Message{StickerMessage: &waE2E.StickerMessage{}}, nil, 1},
		{"location", budi, &waE2E.Message{LocationMessage: &waE2E.LocationMessage{}}, nil, 1},
		{"contact", budi, &waE2E.Message{ContactMessage: &waE2E.ContactMessage{}}, nil, 1},
		{"poll", budi, &waE2E.Message{PollCreationMessage: &waE2E.PollCreationMessage{Name: proto.String("?")}}, nil, 1},
		{"reaction", budi, &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Text: proto.String("a")}}, nil, 0},
		{"edit", budi, edit, nil, 0},
		{"deletion", budi, protocol(waE2E.ProtocolMessage_REVOKE, "OUT", nil), nil, 0},
		{"pin", budi, &waE2E.Message{PinInChatMessage: &waE2E.PinInChatMessage{}}, nil, 0},
		{"status", types.StatusBroadcastJID, textMessage("hi"), nil, 0},
		{"failed", budi, textMessage("hi"), whatsmeow.ErrNotConnected, 0},
	} {
		before := count()
		fail = test.fail
		d.send(t.Context(), test.to, test.msg)
		if got := count() - before; got != test.want {
			t.Errorf("%s counted %v times, want %v", test.name, got, test.want)
		}
	}
}
