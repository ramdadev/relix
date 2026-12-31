package whatsapp

import (
	"context"
	"errors"
	"sync"
	"testing"

	"go.mau.fi/whatsmeow"
)

func TestPhotoCache(t *testing.T) {
	var c photoCache
	ctx := t.Context()
	asked := 0
	answer := func(url string, err error) func(context.Context) (string, error) {
		return func(context.Context) (string, error) { asked++; return url, err }
	}
	maya, budi := photoKey{"1", "maya"}, photoKey{"1", "budi"}

	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if url, err := c.get(ctx, maya, answer("photo", nil)); url != "photo" || err != nil {
				t.Errorf("got %q, %v", url, err)
			}
		})
	}
	wg.Wait()
	if asked != 1 {
		t.Errorf("asked %d times for one photo", asked)
	}

	for range 2 {
		c.get(ctx, budi, answer("", nil))
	}
	if asked != 2 {
		t.Error("asked again for someone without a photo")
	}
	c.forget(maya)
	if url, _ := c.get(ctx, maya, answer("new", nil)); url != "new" {
		t.Errorf("a changed photo is still %q", url)
	}

	// A failure isn't remembered, but too many requests stop them all for a while.
	other := photoKey{"1", "other"}
	c.get(ctx, other, answer("", errors.New("offline")))
	if url, _ := c.get(ctx, other, answer("back", nil)); url != "back" {
		t.Errorf("after a failure: %q", url)
	}
	c.get(ctx, photoKey{"1", "a"}, answer("", whatsmeow.ErrIQRateOverLimit))
	before := asked
	if _, err := c.get(ctx, photoKey{"1", "b"}, answer("x", nil)); !errors.Is(err, errPhotosPaused) || asked != before {
		t.Errorf("not paused: %v", err)
	}
	if url, _ := c.get(ctx, maya, answer("", nil)); url != "new" {
		t.Error("known photos should still work during the pause")
	}
	if url, _ := c.get(ctx, photoKey{"2", "b"}, answer("x", nil)); url != "x" {
		t.Error("another number shouldn't be paused")
	}
}
