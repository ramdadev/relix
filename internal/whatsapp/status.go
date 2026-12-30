package whatsapp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

// statusLifetime is how long WhatsApp shows a status.
const statusLifetime = 24 * time.Hour

// ErrStatusNotFound means the status isn't this number's own, or is gone.
var ErrStatusNotFound = errors.New("status not found")

// InvalidStatus explains why a status was refused.
type InvalidStatus string

func (e InvalidStatus) Error() string { return string(e) }

// Status is an update the number itself posted, from Relix or from the phone.
type Status struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"` // text, image, video or audio
	Text       string    `json:"text,omitempty"`
	MediaMime  string    `json:"media_mime,omitempty"`
	Background uint32    `json:"background_color,omitempty"` // ARGB, for text and audio
	Time       time.Time `json:"time"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// Statuses lists the updates of a number that are still visible, the newest first.
func (m *Manager) Statuses(ctx context.Context, deviceID string) ([]Status, error) {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	rows, err := db.QueryContext(ctx, db.sql(`SELECT `+messageColumns+`, m.expires, m.raw FROM relix_messages m
		WHERE m.device_id = ? AND m.chat = ? AND m.from_me = 1 AND m.revoked = 0 AND m.expires > ? ORDER BY m.pos DESC`),
		deviceID, types.StatusBroadcastJID.String(), time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	statuses := []Status{}
	for rows.Next() {
		var expires int64
		var raw []byte
		msg, err := m.scanMessage(deviceID, rows.Scan, &expires, &raw)
		if err != nil {
			return nil, err
		}
		s := Status{ID: msg.ID, Type: msg.Type, Text: msg.Text, MediaMime: msg.MediaMime, Time: msg.Time, ExpiresAt: time.Unix(expires, 0).UTC()}
		if msg.Type == "text" || msg.Type == "audio" {
			original := &waE2E.Message{}
			if raw, err = m.vault.openBytes(raw, deviceID, msg.ID, "raw"); err == nil {
				err = proto.Unmarshal(raw, original)
			}
			if err != nil {
				return nil, err
			}
			s.Background = cmp.Or(original.GetExtendedTextMessage().GetBackgroundArgb(), original.GetAudioMessage().GetBackgroundArgb())
		}
		statuses = append(statuses, s)
	}
	return statuses, rows.Err()
}

// StatusPost is a new status.
type StatusPost struct {
	Kind       string // text, image, video or audio
	Text       string // the caption of an image or video
	Background uint32 // ARGB, behind text and audio
	Data       []byte // the file, for anything but text
	Audience   StatusAudience
}

// PostStatus posts a status (story) and returns its ID.
func (m *Manager) PostStatus(ctx context.Context, deviceID string, post StatusPost) (string, error) {
	if post.Background == 0 {
		post.Background = 0xFF1FA9FF
	}
	mime, err := statusMime(post)
	if err != nil {
		return "", err
	}
	people, err := post.Audience.people()
	if err != nil {
		return "", err
	}
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	if people != nil {
		people.phone = func(jid types.JID) types.JID { return d.phoneJID(jid, types.EmptyJID) }
		ctx = context.WithValue(ctx, audienceKey{}, people)
		// Asks for the recipients the way sending does, so nothing goes out if narrowing them failed.
		recipients, err := d.wac.DangerousInternals().GetStatusBroadcastRecipients(ctx)
		if err != nil {
			return "", err
		}
		if err := people.check(recipients); err != nil {
			return "", err
		}
	}
	msg, err := d.statusMessage(ctx, post, mime)
	if err != nil {
		return "", err
	}
	resp, err := d.send(ctx, types.StatusBroadcastJID, msg)
	return resp.ID, err
}

func (d *device) statusMessage(ctx context.Context, post StatusPost, mime string) (*waE2E.Message, error) {
	if post.Kind == "text" {
		return &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:           proto.String(post.Text),
			BackgroundArgb: proto.Uint32(post.Background),
			Font:           waE2E.ExtendedTextMessage_SYSTEM.Enum(),
		}}, nil
	}
	kind := map[string]whatsmeow.MediaType{"image": whatsmeow.MediaImage, "video": whatsmeow.MediaVideo, "audio": whatsmeow.MediaAudio}[post.Kind]
	file, err := d.wac.Upload(ctx, post.Data, kind)
	if err != nil {
		return nil, err
	}
	switch post.Kind {
	case "image":
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
			URL: &file.URL, DirectPath: &file.DirectPath, MediaKey: file.MediaKey,
			FileEncSHA256: file.FileEncSHA256, FileSHA256: file.FileSHA256, FileLength: &file.FileLength,
			Mimetype: &mime, Caption: &post.Text,
		}}, nil
	case "video":
		return &waE2E.Message{VideoMessage: &waE2E.VideoMessage{
			URL: &file.URL, DirectPath: &file.DirectPath, MediaKey: file.MediaKey,
			FileEncSHA256: file.FileEncSHA256, FileSHA256: file.FileSHA256, FileLength: &file.FileLength,
			Mimetype: &mime, Caption: &post.Text, Seconds: proto.Uint32(mp4Seconds(post.Data)),
		}}, nil
	}
	return &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
		URL: &file.URL, DirectPath: &file.DirectPath, MediaKey: file.MediaKey,
		FileEncSHA256: file.FileEncSHA256, FileSHA256: file.FileSHA256, FileLength: &file.FileLength,
		Mimetype: &mime, PTT: proto.Bool(true), Seconds: proto.Uint32(opusSeconds(post.Data)), BackgroundArgb: &post.Background,
	}}, nil
}

// statusMime checks that the file is something phones can show, and returns its type.
func statusMime(post StatusPost) (string, error) {
	data := post.Data
	switch post.Kind {
	case "text":
		if strings.TrimSpace(post.Text) == "" {
			return "", InvalidStatus("text required")
		}
		return "", nil
	case "image":
		if mime := http.DetectContentType(data); strings.HasPrefix(mime, "image/") {
			return mime, nil
		}
		return "", InvalidStatus("this is not a photo")
	case "video":
		if len(data) > 12 && string(data[4:8]) == "ftyp" {
			switch string(data[8:12]) {
			case "qt  ", "M4A ", "M4B ", "heic", "mif1", "avif":
			default:
				return "video/mp4", nil
			}
		}
		return "", InvalidStatus("this is not an MP4 video")
	case "audio":
		if bytes.HasPrefix(data, []byte("OggS")) && bytes.Contains(data[:min(len(data), 128)], []byte("OpusHead")) {
			return "audio/ogg; codecs=opus", nil
		}
		return "", InvalidStatus("this is not an OGG file with Opus audio")
	}
	return "", InvalidStatus("unknown kind of status")
}

// mp4Seconds reads the length of a video from its header, or returns 0.
func mp4Seconds(data []byte) uint32 {
	at := bytes.Index(data, []byte("mvhd"))
	if at < 0 || len(data) < at+36 {
		return 0
	}
	header := data[at+4:]
	scale, length := uint64(binary.BigEndian.Uint32(header[12:])), uint64(binary.BigEndian.Uint32(header[16:]))
	if header[0] == 1 { // 64-bit times
		scale, length = uint64(binary.BigEndian.Uint32(header[20:])), binary.BigEndian.Uint64(header[24:])
	}
	if scale == 0 {
		return 0
	}
	return uint32(min(length/scale, 24*3600))
}

// opusSeconds reads the length of an OGG file from its last page. Opus counts 48000 samples a second.
func opusSeconds(data []byte) uint32 {
	at := bytes.LastIndex(data, []byte("OggS"))
	if at < 0 || len(data) < at+14 {
		return 0
	}
	return uint32(min(binary.LittleEndian.Uint64(data[at+6:])/48000, 24*3600))
}

// DeleteStatus takes back a status of the number itself, for everyone.
func (m *Manager) DeleteStatus(ctx context.Context, deviceID, id string) error {
	if m.loadOriginal(`id = ? AND chat = ? AND from_me = 1 AND revoked = 0`, deviceID, id, types.StatusBroadcastJID.String()) == nil {
		return ErrStatusNotFound
	}
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	_, err := d.send(ctx, types.StatusBroadcastJID, d.wac.BuildRevoke(types.StatusBroadcastJID, types.EmptyJID, id))
	return err
}
