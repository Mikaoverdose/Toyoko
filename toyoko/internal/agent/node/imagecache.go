package node

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/client"
)

const (
	// imagesMaxAge limits the harm of a change that Docker did not announce.
	imagesMaxAge = 5 * time.Minute
	// watchRetry is how long to wait before watching Docker again.
	watchRetry = 5 * time.Second
)

// imageCache keeps Docker's image list, which takes Docker long to make when
// there are many images. It only keeps one while WatchImages would notice
// that it is outdated.
type imageCache struct {
	mu       sync.Mutex
	watching bool
	// version changes whenever the list is dropped, so that a list requested before a
	// change is not kept after it.
	version int
	images  []image.Summary
	at      time.Time // zero when there is no list
}

func (c *imageCache) reset(watching bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.watching = watching
	c.clear()
}

// forget drops the list after a change made here, whose event may come later
// than the next request.
func (c *imageCache) forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clear()
}

// clear needs c.mu.
func (c *imageCache) clear() {
	c.version++
	c.images, c.at = nil, time.Time{}
}

// imageList returns Docker's image list, which callers must not change.
func (d *Docker) imageList(ctx context.Context) ([]image.Summary, error) {
	c := &d.images
	c.mu.Lock()
	images, version, fresh := c.images, c.version, time.Since(c.at) < imagesMaxAge
	c.mu.Unlock()
	if fresh {
		return images, nil
	}
	res, err := d.client.ImageList(ctx, client.ImageListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.watching && c.version == version {
		c.images, c.at = res.Items, time.Now()
	}
	return res.Items, nil
}

// WatchImages lets Images reuse Docker's image list until an image changes.
// It returns when ctx ends.
func (d *Docker) WatchImages(ctx context.Context, log *slog.Logger) {
	for {
		err := d.watchImages(ctx)
		if ctx.Err() != nil {
			return
		}
		log.Warn("watch images", slog.Any("err", err))
		select {
		case <-ctx.Done():
			return
		case <-time.After(watchRetry):
		}
	}
}

func (d *Docker) watchImages(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Returns once Docker sends events, so no change after it is missed.
	res := d.client.Events(ctx, client.EventsListOptions{
		Filters: make(client.Filters).Add("type", string(events.ImageEventType)),
	})
	select {
	case err := <-res.Err:
		return err
	default:
	}
	d.images.reset(true)
	defer d.images.reset(false)
	for {
		select {
		case err := <-res.Err:
			return err
		case <-res.Messages:
			d.images.reset(true)
		}
	}
}
