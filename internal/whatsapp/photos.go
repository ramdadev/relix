package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"golang.org/x/time/rate"
)

const (
	photoLifetime = 6 * time.Hour // the links work for days, but people change their photo
	photoTimeout  = 10 * time.Second
	photoPause    = 10 * time.Minute // after WhatsApp says it was asked too much
	maxPhotos     = 10_000
)

var errPhotosPaused = errors.New("WhatsApp wants fewer requests for photos; try again in a few minutes")

// photoCache remembers the small photos of chats. Each one is a question to WhatsApp, so
// they are asked one at a time per number, and not again for a while, also if there is none.
type photoCache struct {
	mu      sync.Mutex
	photos  map[photoKey]photo
	devices map[string]*photoQueue
}

type photoKey struct{ device, jid string }

type photo struct {
	url     string // empty if there is none, or it is hidden
	expires time.Time
}

type photoQueue struct {
	turn        chan struct{}
	limit       *rate.Limiter
	pausedUntil time.Time // guarded by photoCache.mu
}

func (c *photoCache) lookup(key photoKey) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	found, ok := c.photos[key]
	return found.url, ok && time.Now().Before(found.expires)
}

func (c *photoCache) forget(key photoKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.photos, key)
}

func (c *photoCache) queue(device string) *photoQueue {
	c.mu.Lock()
	defer c.mu.Unlock()
	q, ok := c.devices[device]
	if !ok {
		if c.devices == nil {
			c.devices = make(map[string]*photoQueue)
		}
		q = &photoQueue{turn: make(chan struct{}, 1), limit: rate.NewLimiter(rate.Every(500*time.Millisecond), 15)}
		c.devices[device] = q
	}
	return q
}

func (c *photoCache) get(ctx context.Context, key photoKey, fetch func(context.Context) (string, error)) (string, error) {
	if url, ok := c.lookup(key); ok {
		return url, nil
	}
	q := c.queue(key.device)
	select {
	case q.turn <- struct{}{}:
		defer func() { <-q.turn }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if url, ok := c.lookup(key); ok { // someone else asked in the meantime
		return url, nil
	}
	c.mu.Lock()
	paused := time.Now().Before(q.pausedUntil)
	c.mu.Unlock()
	if paused {
		return "", errPhotosPaused
	}
	if err := q.limit.Wait(ctx); err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, photoTimeout)
	defer cancel()
	url, err := fetch(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if errors.Is(err, whatsmeow.ErrIQRateOverLimit) {
		q.pausedUntil = time.Now().Add(photoPause)
		return "", errPhotosPaused
	}
	if err != nil {
		return "", err
	}
	if c.photos == nil || len(c.photos) >= maxPhotos {
		c.photos = make(map[photoKey]photo)
	}
	c.photos[key] = photo{url, time.Now().Add(photoLifetime)}
	return url, nil
}

// GetProfilePicture returns the address of a profile picture, or nothing if there is none or
// it is hidden. An empty phone means the number's own. Previews are small and remembered.
func (m *Manager) GetProfilePicture(ctx context.Context, deviceID, phone string, preview bool) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	jid := parseJID(phone)
	if phone == "" {
		if d.wac.Store.ID == nil {
			return "", nil
		}
		jid = d.wac.Store.ID.ToNonAD()
	}
	fetch := func(ctx context.Context) (string, error) {
		pic, err := d.wac.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{Preview: preview})
		if errors.Is(err, whatsmeow.ErrProfilePictureNotSet) || errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized) {
			return "", nil
		}
		if err != nil || pic == nil {
			return "", err
		}
		return pic.URL, nil
	}
	if !preview {
		return fetch(ctx)
	}
	return m.photos.get(ctx, photoKey{d.number(), jid.String()}, fetch)
}
