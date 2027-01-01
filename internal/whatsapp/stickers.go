package whatsapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

// The phone shares its favorite stickers with linked devices, and the recently used ones when a
// number is linked. Relix keeps the files, because WhatsApp's links to them stop working.

const (
	maxRecentStickers = 60
	maxStickerSize    = 2 << 20
	stickerTimeout    = 30 * time.Second
	stickerRetry      = time.Minute // between attempts to read the favorites
)

// ErrStickerNotFound means Relix doesn't have the file of this sticker.
var ErrStickerNotFound = errors.New("sticker not found")

// Stickers are the ones the phone and Relix use, by the ID their file is available under.
type Stickers struct {
	Favorites []string `json:"favorites"` // the last added first
	Recent    []string `json:"recent"`    // the last used first
	Loading   bool     `json:"loading"`   // more may follow in a moment
}

type stickerState struct {
	mu      sync.Mutex
	running bool
	again   bool
	wanted  bool // someone is looking, so the favorites are needed
	synced  bool
	tried   time.Time
}

func (m *Manager) initStickers(ctx context.Context) error {
	blob := "BLOB"
	if m.dbDriver == "pgx" {
		blob = "BYTEA"
	}
	// The vault encrypts info and file. favorite and used are times in milliseconds, or 0.
	_, err := m.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS relix_stickers (
		device_id TEXT NOT NULL,
		id        TEXT NOT NULL,
		favorite  BIGINT NOT NULL,
		used      BIGINT NOT NULL,
		failed    INTEGER NOT NULL DEFAULT 0,
		info      `+blob+` NOT NULL,
		file      `+blob+`,
		PRIMARY KEY (device_id, id)
	)`)
	return err
}

// Stickers lists the stickers whose file is here, and starts loading the others.
func (m *Manager) Stickers(ctx context.Context, deviceID string) (Stickers, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return Stickers{}, fmt.Errorf("device %q not found", deviceID)
	}
	loading := d.loadStickers(true)
	favorites, err := m.stickerIDs(ctx, `SELECT id FROM relix_stickers WHERE device_id = ? AND favorite > 0 AND file IS NOT NULL ORDER BY favorite DESC, id`, d.number())
	if err != nil {
		return Stickers{}, err
	}
	recent, err := m.stickerIDs(ctx, `SELECT id FROM relix_stickers WHERE device_id = ? AND used > 0 AND file IS NOT NULL ORDER BY used DESC, id LIMIT ?`, d.number(), maxRecentStickers)
	return Stickers{favorites, recent, loading}, err
}

func (m *Manager) stickerIDs(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := m.db.QueryContext(ctx, m.rewrite(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// StickerFile returns a sticker as WebP.
func (m *Manager) StickerFile(ctx context.Context, deviceID, id string) ([]byte, error) {
	var sealed []byte
	err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT file FROM relix_stickers WHERE device_id = ? AND id = ?`), deviceID, id).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) || err == nil && len(sealed) == 0 {
		return nil, ErrStickerNotFound
	}
	if err != nil {
		return nil, err
	}
	return m.vault.openBytes(sealed, deviceID, id, "sticker")
}

// loadStickers gets the files that are missing, in the background. It reports whether that is
// still going on. The favorites are read the first time someone looks at them.
func (d *device) loadStickers(wanted bool) bool {
	s := &d.stickers
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wanted = s.wanted || wanted
	if s.running {
		s.again = true
		return true
	}
	if !d.online() {
		return false
	}
	sync := s.wanted && !s.synced && time.Since(s.tried) > stickerRetry
	if !sync {
		missing, err := d.mgr.stickerIDs(context.Background(), `SELECT id FROM relix_stickers WHERE device_id = ? AND file IS NULL AND failed = 0 LIMIT 1`, d.number())
		if err != nil || len(missing) == 0 {
			return false
		}
	}
	s.running = true
	go d.runStickers()
	return true
}

func (d *device) runStickers() {
	defer logPanic("stickers")
	s := &d.stickers
	done := false
	defer func() {
		if !done { // otherwise the next run may have started already
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}
	}()
	ctx := context.Background()
	for {
		s.mu.Lock()
		sync := s.wanted && !s.synced && time.Since(s.tried) > stickerRetry
		if sync {
			s.tried = time.Now()
		}
		s.again = false
		s.mu.Unlock()
		if sync {
			err := d.syncStickers(ctx)
			if err != nil {
				slog.Warn("reading the favorite stickers of the phone failed", "device", d.number(), "err", err)
			}
			s.mu.Lock()
			s.synced = err == nil
			s.mu.Unlock()
		}
		if err := d.downloadStickers(ctx); err != nil {
			slog.Warn("loading stickers failed", "device", d.number(), "err", err)
			return
		}
		s.mu.Lock()
		if !s.again {
			s.running, done = false, true
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
}

// syncStickers takes over the favorites of the phone, and the stickers in the saved messages.
func (d *device) syncStickers(ctx context.Context) error {
	m, number := d.mgr, d.number()
	sent, err := m.sentStickers(ctx, number)
	if err != nil {
		return err
	}
	for _, id := range sent {
		if evt := m.originalMessage(number, id); evt != nil {
			d.stickerUsed(ctx, evt.Message.GetStickerMessage(), evt.Info.Timestamp)
		}
	}
	m.pruneStickers(ctx, number)

	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	changes, err := d.phoneStickers(ctx)
	if err != nil {
		return err
	}
	favorites := map[string]bool{}
	for _, change := range changes { // a later change replaces an earlier one
		if id := favoriteID(change); id != "" {
			favorites[id] = change.GetStickerAction().GetIsFavorite()
			d.favoriteChanged(ctx, change)
		}
	}
	// Those removed while Relix was not linked or running.
	stored, err := m.stickerIDs(ctx, `SELECT id FROM relix_stickers WHERE device_id = ? AND favorite > 0`, number)
	if err != nil {
		return err
	}
	for _, id := range stored {
		if !favorites[id] {
			err = errors.Join(err, m.unfavorite(ctx, number, id))
		}
	}
	slog.Info("read the favorite stickers of the phone", "device", number, "count", len(favorites))
	return err
}

func (m *Manager) sentStickers(ctx context.Context, deviceID string) ([]string, error) {
	m.history.mu.RLock()
	defer m.history.mu.RUnlock()
	db := m.history.db
	rows, err := db.QueryContext(ctx, db.sql(`SELECT id FROM relix_messages WHERE device_id = ? AND type = 'sticker' AND from_me = 1 AND revoked = 0 ORDER BY pos DESC LIMIT ?`), deviceID, maxRecentStickers)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// readPhoneStickers reads the favorites from WhatsApp's copy of the phone's settings. It uses its
// own bookkeeping, so the syncing of chats, which shares that copy, doesn't notice.
func (d *device) readPhoneStickers(ctx context.Context) ([]*events.AppState, error) {
	const name = appstate.WAPatchRegularLow
	proc := appstate.NewProcessor(&store.Device{AppState: &tempAppState{macs: map[string][]byte{}}, AppStateKeys: d.wac.Store.AppStateKeys}, waLog.Noop)
	var state appstate.HashState
	var changes []*events.AppState
	for more, first := true, true; more; first = false {
		patches, err := d.wac.DangerousInternals().FetchAppStatePatches(ctx, name, state.Version, first)
		if err != nil {
			return nil, err
		}
		var mutations []appstate.Mutation
		before := state.Version
		mutations, state, err = proc.DecodePatches(ctx, patches, state, true)
		if err != nil {
			return nil, err
		}
		for _, mutation := range mutations {
			if len(mutation.Index) > 1 && mutation.Index[0] == appstate.IndexFavoriteSticker {
				changes = append(changes, &events.AppState{Index: mutation.Index, SyncActionValue: mutation.Action})
			}
		}
		more = patches.HasMorePatches && state.Version > before
	}
	return changes, nil
}

// tempAppState is the bookkeeping for reading the phone's settings once.
type tempAppState struct {
	version uint64
	hash    [128]byte
	macs    map[string][]byte
}

func (s *tempAppState) PutAppStateVersion(_ context.Context, _ string, version uint64, hash [128]byte) error {
	s.version, s.hash = version, hash
	return nil
}

func (s *tempAppState) GetAppStateVersion(context.Context, string) (uint64, [128]byte, error) {
	return s.version, s.hash, nil
}

func (s *tempAppState) DeleteAppStateVersion(context.Context, string) error { return nil }

func (s *tempAppState) PutAppStateMutationMACs(_ context.Context, _ string, _ uint64, mutations []store.AppStateMutationMAC) error {
	for _, mutation := range mutations {
		s.macs[string(mutation.IndexMAC)] = mutation.ValueMAC
	}
	return nil
}

func (s *tempAppState) DeleteAppStateMutationMACs(_ context.Context, _ string, indexMACs [][]byte) error {
	for _, mac := range indexMACs {
		delete(s.macs, string(mac))
	}
	return nil
}

func (s *tempAppState) GetAppStateMutationMAC(_ context.Context, _ string, indexMAC []byte) ([]byte, error) {
	return s.macs[string(indexMAC)], nil
}

// favoriteID returns the ID of the sticker a change is about, or "" when it is about something else.
func favoriteID(change *events.AppState) string {
	if len(change.Index) < 2 || change.Index[0] != appstate.IndexFavoriteSticker || change.GetStickerAction() == nil {
		return ""
	}
	// This is the hash of the file, which recently used stickers have as well.
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if hash, err := encoding.DecodeString(change.Index[1]); err == nil && len(hash) == sha256.Size {
			return hex.EncodeToString(hash)
		}
	}
	hash := sha256.Sum256([]byte(change.Index[1]))
	return hex.EncodeToString(hash[:])
}

// favoriteChanged follows a sticker that became a favorite on the phone, or no longer is one.
func (d *device) favoriteChanged(ctx context.Context, change *events.AppState) {
	id, a := favoriteID(change), change.GetStickerAction()
	if id == "" {
		return
	}
	var err error
	if !a.GetIsFavorite() {
		err = d.mgr.unfavorite(ctx, d.number(), id)
	} else {
		at := change.GetTimestamp()
		if at <= 0 {
			at = 1
		}
		err = d.mgr.putSticker(ctx, d.number(), id, at, 0, &waE2E.StickerMessage{
			DirectPath: a.DirectPath, MediaKey: a.MediaKey, FileEncSHA256: a.FileEncSHA256, Mimetype: a.Mimetype, IsLottie: a.IsLottie,
		})
	}
	if err != nil {
		slog.Warn("storing a favorite sticker failed", "device", d.number(), "err", err)
	}
}

// recentStickers takes over what was used on the phone before the number was linked.
func (d *device) recentStickers(ctx context.Context, recent []*waHistorySync.StickerMetadata) {
	if len(recent) == 0 {
		return
	}
	for _, s := range recent {
		at := time.Unix(s.GetLastStickerSentTS(), 0)
		if s.GetLastStickerSentTS() > 1e11 {
			at = time.UnixMilli(s.GetLastStickerSentTS())
		}
		d.stickerUsed(ctx, &waE2E.StickerMessage{
			DirectPath: s.DirectPath, MediaKey: s.MediaKey, FileEncSHA256: s.FileEncSHA256, FileSHA256: s.FileSHA256, Mimetype: s.Mimetype, IsLottie: s.IsLottie,
		}, at)
	}
	d.mgr.pruneStickers(ctx, d.number())
	d.loadStickers(false)
}

// stickerUsed remembers a sticker that was sent from this number.
func (d *device) stickerUsed(ctx context.Context, s *waE2E.StickerMessage, at time.Time) {
	if len(s.GetFileSHA256()) != sha256.Size {
		return
	}
	if err := d.mgr.putSticker(ctx, d.number(), hex.EncodeToString(s.GetFileSHA256()), 0, max(at.UnixMilli(), 1), s); err != nil {
		slog.Warn("storing a used sticker failed", "device", d.number(), "err", err)
	}
}

// putSticker adds a sticker, or updates it when this is newer.
func (m *Manager) putSticker(ctx context.Context, deviceID, id string, favorite, used int64, s *waE2E.StickerMessage) error {
	if s.GetIsLottie() || s.GetDirectPath() == "" { // browsers can't show Lottie
		return nil
	}
	info, err := proto.Marshal(&waE2E.StickerMessage{
		DirectPath: s.DirectPath, MediaKey: s.MediaKey, FileEncSHA256: s.FileEncSHA256, FileSHA256: s.FileSHA256, Mimetype: s.Mimetype,
	})
	if err != nil {
		return err
	}
	newer := `excluded.favorite > relix_stickers.favorite OR excluded.used > relix_stickers.used`
	_, err = m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_stickers (device_id, id, favorite, used, info) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (device_id, id) DO UPDATE SET
			info = CASE WHEN `+newer+` THEN excluded.info ELSE relix_stickers.info END,
			failed = CASE WHEN `+newer+` THEN 0 ELSE relix_stickers.failed END,
			favorite = CASE WHEN excluded.favorite > relix_stickers.favorite THEN excluded.favorite ELSE relix_stickers.favorite END,
			used = CASE WHEN excluded.used > relix_stickers.used THEN excluded.used ELSE relix_stickers.used END`),
		deviceID, id, favorite, used, m.vault.sealBytes(info, deviceID, id, "info"))
	return err
}

func (m *Manager) unfavorite(ctx context.Context, deviceID, id string) error {
	if _, err := m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_stickers SET favorite = 0 WHERE device_id = ? AND id = ?`), deviceID, id); err != nil {
		return err
	}
	_, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_stickers WHERE device_id = ? AND id = ? AND used = 0`), deviceID, id)
	return err
}

// pruneStickers deletes those that are neither a favorite nor used recently.
func (m *Manager) pruneStickers(ctx context.Context, deviceID string) {
	if _, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_stickers WHERE device_id = ? AND favorite = 0 AND used < (
		SELECT MIN(used) FROM (SELECT used FROM relix_stickers WHERE device_id = ? AND used > 0 ORDER BY used DESC LIMIT ?) AS latest)`),
		deviceID, deviceID, maxRecentStickers); err != nil {
		slog.Warn("deleting old stickers failed", "device", deviceID, "err", err)
	}
}

// downloadStickers gets the missing files one by one. It stops when there is no connection.
func (d *device) downloadStickers(ctx context.Context) error {
	m, number := d.mgr, d.number()
	ids, err := m.stickerIDs(ctx, `SELECT id FROM relix_stickers WHERE device_id = ? AND file IS NULL AND failed = 0 ORDER BY favorite DESC, used DESC`, number)
	if err != nil {
		return err
	}
	for _, id := range ids {
		var sealed []byte
		err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT info FROM relix_stickers WHERE device_id = ? AND id = ?`), number, id).Scan(&sealed)
		if errors.Is(err, sql.ErrNoRows) {
			continue // just removed
		}
		if err != nil {
			return err
		}
		info, err := m.vault.openBytes(sealed, number, id, "info")
		s := &waE2E.StickerMessage{}
		if err = errors.Join(err, proto.Unmarshal(info, s)); err != nil {
			return err
		}
		fetchCtx, cancel := context.WithTimeout(ctx, stickerTimeout)
		data, err := d.fetchSticker(fetchCtx, s)
		cancel()
		if err != nil && !d.online() {
			return err
		}
		if err == nil && (len(data) > maxStickerSize || !isWebP(data)) {
			err = errors.New("not a sticker that browsers can show")
		}
		if err != nil {
			slog.Info("a sticker of the phone is not available", "device", number, "err", err)
			_, err = m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_stickers SET failed = 1 WHERE device_id = ? AND id = ?`), number, id)
		} else {
			_, err = m.db.ExecContext(ctx, m.rewrite(`UPDATE relix_stickers SET file = ? WHERE device_id = ? AND id = ?`), m.vault.sealBytes(data, number, id, "sticker"), number, id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// downloadSticker gets the file of a sticker from WhatsApp.
func (d *device) downloadSticker(ctx context.Context, s *waE2E.StickerMessage) ([]byte, error) {
	data, err := d.wac.DownloadMediaWithPath(ctx, s.GetDirectPath(), s.GetFileEncSHA256(), s.GetFileSHA256(), s.GetMediaKey(), whatsmeow.MediaImage, "", false)
	// Favorites come without this hash. The encrypted file was checked against its own hash and key.
	if len(s.GetFileSHA256()) == 0 && len(s.GetFileEncSHA256()) > 0 && len(data) > 0 && errors.Is(err, whatsmeow.ErrInvalidMediaSHA256) {
		err = nil
	}
	return data, err
}

func isWebP(data []byte) bool {
	return len(data) > 30 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP"))
}

// webPInfo reads the size of a WebP file and whether it moves. Without that, phones may show a
// moving sticker as a still one.
func webPInfo(data []byte) (width, height uint32, animated bool) {
	if !isWebP(data) {
		return 0, 0, false
	}
	switch string(data[12:16]) {
	case "VP8X":
		size := func(b []byte) uint32 { return (uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16) + 1 }
		return size(data[24:27]), size(data[27:30]), data[20]&2 != 0
	case "VP8L":
		bits := binary.LittleEndian.Uint32(data[21:25])
		return bits&0x3fff + 1, bits>>14&0x3fff + 1, false
	case "VP8 ":
		return uint32(binary.LittleEndian.Uint16(data[26:28]) & 0x3fff), uint32(binary.LittleEndian.Uint16(data[28:30]) & 0x3fff), false
	}
	return 0, 0, false
}
