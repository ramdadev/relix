package whatsapp

import (
	"cmp"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// ErrNoLinkImage means the preview of a link has no picture.
var ErrNoLinkImage = errors.New("this message has no link picture")

const maxLinkText = 300

// Link is the preview of a link in a message. The sender's app made it, so Relix doesn't have to
// open what others send, but it can also say something else than the page does.
type Link struct {
	URL         string `json:"url"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	HasImage    bool   `json:"has_image"`
}

// linkPreview returns the preview that came with a message, if its link is still in the text.
func linkPreview(msg *waE2E.Message, text string) *Link {
	m := msg.GetExtendedTextMessage()
	address := m.GetMatchedText()
	if address == "" || (m.GetTitle() == "" && m.GetDescription() == "") || !strings.Contains(text, address) {
		return nil
	}
	if lower := strings.ToLower(address); !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		address = "https://" + address
	}
	target, err := url.Parse(address)
	if err != nil || target.Hostname() == "" || (target.Scheme != "http" && target.Scheme != "https") {
		return nil
	}
	return &Link{target.String(), shortText(m.GetTitle()), shortText(m.GetDescription()), linkImageType(m) != ""}
}

// linkImageType is empty when there is no picture, or something else in its place.
func linkImageType(m *waE2E.ExtendedTextMessage) string {
	kind := http.DetectContentType(m.GetJPEGThumbnail())
	if kind == "image/jpeg" || kind == "image/png" {
		return kind
	}
	return ""
}

// addLink fills in the link of a message from how WhatsApp delivered it.
func (m *Manager) addLink(deviceID string, msg *Message, raw []byte) {
	if len(raw) == 0 || msg.Revoked || !strings.Contains(msg.Text, ".") {
		return
	}
	raw, err := m.vault.openBytes(raw, deviceID, msg.ID, "raw")
	original := &waE2E.Message{}
	if err := cmp.Or(err, proto.Unmarshal(raw, original)); err != nil {
		slog.Warn("a stored message is unreadable", "device", deviceID, "id", msg.ID, "err", err)
		return
	}
	msg.Link = linkPreview(original, msg.Text)
}

// LinkImage returns the small picture in the preview of a link, and its type.
func (m *Manager) LinkImage(deviceID, id string) ([]byte, string, error) {
	evt := m.originalMessage(deviceID, id)
	if evt == nil {
		return nil, "", ErrNoLinkImage
	}
	preview := evt.Message.GetExtendedTextMessage()
	kind := linkImageType(preview)
	if kind == "" {
		return nil, "", ErrNoLinkImage
	}
	return preview.GetJPEGThumbnail(), kind, nil
}
