package whatsapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"slices"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// animatedSticker is the start of a moving WebP of 512 x 300.
func animatedSticker(name string) []byte {
	data := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\xff\x01\x00\x2b\x01\x00"), name...)
	return append(data, make([]byte, 8)...)
}

// testStickers is part of TestStorage, so it runs on both databases.
func testStickers(t *testing.T, m *Manager) {
	ctx := t.Context()
	d := linkedDevice(m)
	defer delete(m.linked, ownNumber)
	d.wac.Store.LIDs = m.container.LIDMap
	person := types.NewJID("628555009", types.DefaultUserServer)
	defer m.deleteMessages(ctx, ownNumber, `chat = ?`, person.String())
	defer m.db.ExecContext(ctx, `DELETE FROM relix_stickers`)

	files := map[string][]byte{} // what WhatsApp has, by path
	hash := func(name string) []byte { h := sha256.Sum256(animatedSticker(name)); return h[:] }
	id := func(name string) string { return hex.EncodeToString(hash(name)) }
	for _, name := range []string{"a", "b", "c", "sent", "linked", "new"} {
		files["/"+name] = animatedSticker(name)
	}
	files["/html"] = bytes.Repeat([]byte("<script>"), 9)
	online, fail := true, error(nil)
	d.online = func() bool { return online }
	d.fetchSticker = func(_ context.Context, s *waE2E.StickerMessage) ([]byte, error) {
		if data, ok := files[s.GetDirectPath()]; ok {
			return data, nil
		}
		return nil, whatsmeow.ErrMediaDownloadFailedWith410
	}
	favorite := func(name string, on bool, at int64) *events.AppState {
		return &events.AppState{
			Index:           []string{appstate.IndexFavoriteSticker, base64.StdEncoding.EncodeToString(hash(name))},
			SyncActionValue: &waSyncAction.SyncActionValue{Timestamp: &at, StickerAction: &waSyncAction.StickerAction{DirectPath: proto.String("/" + name), IsFavorite: &on}},
		}
	}
	onPhone := []*events.AppState{favorite("a", true, 1000), favorite("b", true, 2000), favorite("gone", true, 3000), favorite("html", true, 4000), favorite("c", false, 5000)}
	d.phoneStickers = func(context.Context) ([]*events.AppState, error) { return onPhone, fail }
	check := func(what string, favorites, recent []string) {
		t.Helper()
		var got Stickers
		for range 200 {
			var err error
			if got, err = m.Stickers(ctx, ownNumber); err != nil {
				t.Fatal(err)
			}
			if !got.Loading {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		names := func(names []string) []string {
			ids := []string{}
			for _, name := range names {
				ids = append(ids, id(name))
			}
			return ids
		}
		if got.Loading || !slices.Equal(got.Favorites, names(favorites)) || !slices.Equal(got.Recent, names(recent)) {
			t.Errorf("%s: stickers = %+v, want %q and %q", what, got, favorites, recent)
		}
	}
	sticker := func(name string) *waE2E.Message {
		return &waE2E.Message{StickerMessage: &waE2E.StickerMessage{DirectPath: proto.String("/" + name), FileSHA256: hash(name)}}
	}

	// A favorite from an earlier time that the phone no longer has.
	online = false
	d.favoriteChanged(ctx, favorite("new", true, 1))
	now := time.Now()
	d.handleEvent(incoming("ST1", person, own, now, sticker("sent")))
	d.handleEvent(incoming("ST2", person, person, now, sticker("c"))) // from someone else
	check("offline", nil, nil)

	online, fail = true, errors.New("refused")
	check("refused", []string{"new"}, []string{"sent"}) // what was known stays
	d.stickers.mu.Lock()
	d.stickers.tried = time.Time{}
	d.stickers.mu.Unlock()
	fail = nil
	check("favorites", []string{"b", "a"}, []string{"sent"})

	// Changes on the phone, and what it used before it was linked.
	d.handleEvent(favorite("c", true, 6000))
	d.handleEvent(favorite("a", false, 7000))
	seconds := now.Add(-time.Hour).Unix()
	d.handleEvent(&events.HistorySync{Data: &waHistorySync.HistorySync{RecentStickers: []*waHistorySync.StickerMetadata{
		{DirectPath: proto.String("/linked"), FileSHA256: hash("linked"), LastStickerSentTS: &seconds},
		{DirectPath: proto.String("/lottie"), FileSHA256: hash("lottie"), LastStickerSentTS: &seconds, IsLottie: proto.Bool(true)},
	}}})
	check("changed", []string{"c", "b"}, []string{"sent", "linked"})

	// Sending one keeps its size and movement, and makes it the last used.
	var sent *waE2E.StickerMessage
	d.upload = func(_ context.Context, data []byte, _ whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		h := sha256.Sum256(data)
		return whatsmeow.UploadResponse{DirectPath: "/b", FileSHA256: h[:]}, nil
	}
	d.transmit = func(_ context.Context, _ types.JID, msg *waE2E.Message) (whatsmeow.SendResponse, error) {
		sent = msg.GetStickerMessage()
		return whatsmeow.SendResponse{ID: "ST3", Timestamp: now.Add(time.Minute)}, nil
	}
	data, err := m.StickerFile(ctx, ownNumber, id("b"))
	if err != nil || !bytes.Equal(data, files["/b"]) {
		t.Fatalf("file = %q, %v", data, err)
	}
	if _, err := m.SendSticker(ctx, ownNumber, person.User, data); err != nil {
		t.Fatal(err)
	}
	if sent.GetWidth() != 512 || sent.GetHeight() != 300 || !sent.GetIsAnimated() {
		t.Errorf("sent %v", sent)
	}
	check("sent", []string{"c", "b"}, []string{"b", "sent", "linked"})
	for _, wrong := range []string{id("html"), id("gone"), "nothing"} {
		if _, err := m.StickerFile(ctx, ownNumber, wrong); !errors.Is(err, ErrStickerNotFound) {
			t.Errorf("file of %s: %v", wrong, err)
		}
	}

	// Only the last ones stay, and all favorites.
	for n := range maxRecentStickers {
		d.stickerUsed(ctx, sticker("x"+string(rune('0'+n))).StickerMessage, now.Add(time.Duration(n+2)*time.Minute))
	}
	m.pruneStickers(ctx, ownNumber)
	check("pruned", []string{"c", "b"}, []string{"b"})
}
