package whatsapp

import (
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

const tinyPNG = "\x89PNG\r\n\x1a\nrest"

func linkMessage(text, address, title, image string) *waE2E.Message {
	return &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: &text, MatchedText: &address, Title: &title, Description: proto.String("About it"), JPEGThumbnail: []byte(image),
	}}
}

func TestLinkPreview(t *testing.T) {
	for _, tt := range []struct{ text, address, title, want string }{
		{"see https://shop.id/a?b=1 now", "https://shop.id/a?b=1", "Shop", "https://shop.id/a?b=1"},
		{"see shop.id", "shop.id", "Shop", "https://shop.id"},
		{"see HTTPS://shop.id", "HTTPS://shop.id", "Shop", "https://shop.id"},
		{"see https://shop.id", "https://bank.id", "Bank", ""}, // not what the text says
		{"javascript:alert(1)//.", "javascript:alert(1)//.", "Shop", ""},
		{"see https://", "https://", "Shop", ""},
		{"no link", "", "Shop", ""},
	} {
		got := ""
		if link := linkPreview(linkMessage(tt.text, tt.address, tt.title, ""), tt.text); link != nil {
			got = link.URL
			if link.HasImage || link.Title != tt.title {
				t.Errorf("%q = %+v", tt.text, link)
			}
		}
		if got != tt.want {
			t.Errorf("%q = %q, want %q", tt.text, got, tt.want)
		}
	}
	if link := linkPreview(linkMessage("a.id", "a.id", strings.Repeat("é", 1000), "<svg>"), "a.id"); link.HasImage || len([]rune(link.Title)) != maxLinkText+1 {
		t.Errorf("a long title and a false picture = %+v", link)
	}
	if linkPreview(nil, "a.id") != nil || linkPreview(textMessage("a.id"), "a.id") != nil {
		t.Error("a message without a preview has one")
	}
}

func testLinks(t *testing.T, m *Manager) {
	d := linkedDevice(m)
	defer delete(m.linked, ownNumber)
	person := types.NewJID("628555003", types.DefaultUserServer)
	defer m.deleteMessages(t.Context(), ownNumber, `chat = ?`, person.String())
	d.handleEvent(incoming("K1L", person, person, time.Now(), linkMessage("see https://shop.id/a", "https://shop.id/a", "Shop", tinyPNG)))
	d.handleEvent(incoming("K2L", person, person, time.Now(), textMessage("see https://shop.id/a")))
	got, _, err := m.ChatMessages(t.Context(), ownNumber, person.String(), "", 10)
	if err != nil || len(got) != 2 {
		t.Fatalf("messages = %+v, %v", got, err)
	}
	if want := (Link{"https://shop.id/a", "Shop", "About it", true}); got[0].Link == nil || *got[0].Link != want || got[1].Link != nil {
		t.Errorf("links = %+v and %+v", got[0].Link, got[1].Link)
	}
	if data, kind, err := m.LinkImage(ownNumber, "K1L"); string(data) != tinyPNG || kind != "image/png" || err != nil {
		t.Errorf("picture = %q, %q, %v", data, kind, err)
	}
	for _, id := range []string{"K2L", "unknown"} {
		if _, _, err := m.LinkImage(ownNumber, id); err != ErrNoLinkImage {
			t.Errorf("picture of %s = %v", id, err)
		}
	}
}
