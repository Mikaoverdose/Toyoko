// Package updates finds images whose tag has a newer version in the registry.
package updates

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/distribution/reference"

	"toyoko/internal/agent/node"
)

// Node is the part of a node that update checks need.
type Node interface {
	Images(ctx context.Context) ([]node.Image, error)
	RegistryDigest(ctx context.Context, ref string) (string, error)
}

// lookupTimeout is for one tag; a registry that hangs must not stop the rest.
const lookupTimeout = 30 * time.Second

// Checker is safe for concurrent use.
type Checker struct {
	node Node
	log  *slog.Logger

	mu     sync.Mutex
	latest map[string]string // tag → digest in the registry
}

// New returns a checker that knows nothing until Run or Check is called.
func New(n Node, log *slog.Logger) *Checker {
	return &Checker{node: n, log: log, latest: map[string]string{}}
}

// Run checks right away and then on every interval, until ctx ends.
func (c *Checker) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		c.Check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Check looks up every tag that was pulled from a registry. Images built on
// the host have nothing to compare with.
func (c *Checker) Check(ctx context.Context) {
	images, err := c.node.Images(ctx)
	if err != nil {
		if ctx.Err() == nil {
			c.log.Warn("check for image updates", slog.Any("err", err))
		}
		return
	}
	latest := map[string]string{}
	for _, image := range images {
		if len(image.Digests) == 0 {
			continue
		}
		for _, tag := range image.Tags {
			digest, err := c.lookup(ctx, tag)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				// Private, deleted or rate limited: no answer is not "up to date",
				// but there is nothing to offer either.
				c.log.Info("no update information", slog.String("image", tag), slog.Any("err", err))
				continue
			}
			latest[tag] = digest
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.latest = latest
}

func (c *Checker) lookup(ctx context.Context, tag string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	return c.node.RegistryDigest(ctx, tag)
}

// CheckNow looks up only the images of these containers. Unlike Check it
// fails when a registry gives no answer, because someone waits for one.
func (c *Checker) CheckNow(ctx context.Context, containers []node.Container) error {
	for _, container := range containers {
		tag, err := tagOf(container)
		if err != nil {
			return err
		}
		digest, err := c.lookup(ctx, tag)
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.latest[tag] = digest
		c.mu.Unlock()
	}
	return nil
}

// Checked reports whether a registry has answered for all these containers.
// Without that, not being Outdated means nothing.
func (c *Checker) Checked(containers []node.Container) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !slices.ContainsFunc(containers, func(container node.Container) bool {
		tag, err := tagOf(container)
		return err != nil || c.latest[tag] == ""
	})
}

// tagOf returns a container's image name the way Docker lists it, e.g.
// "redis:latest" for "docker.io/library/redis".
func tagOf(container node.Container) (string, error) {
	named, err := reference.ParseDockerRef(container.Image)
	if err != nil {
		return "", err
	}
	return reference.FamiliarString(named), nil
}

// Available reports whether the registry has a newer version of any of the
// image's tags. It compares with the image as it is now, so pulling the new
// version clears it without another lookup.
func (c *Checker) Available(image node.Image) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.ContainsFunc(image.Tags, func(tag string) bool {
		digest := c.latest[tag]
		return digest != "" && !slices.ContainsFunc(image.Digests, func(d string) bool { return strings.HasSuffix(d, "@"+digest) })
	})
}

// Outdated returns the IDs of the containers that would get a newer image if
// their app were pulled and deployed again.
func (c *Checker) Outdated(containers []node.Container, images []node.Image) map[string]bool {
	byTag := map[string]node.Image{}
	for _, image := range images {
		for _, tag := range image.Tags {
			byTag[tag] = image
		}
	}
	outdated := map[string]bool{}
	for _, container := range containers {
		// Docker shows an ID instead of the name once the tag has moved on to
		// another image: a newer one was pulled or built, but not deployed.
		if strings.HasPrefix(container.Image, "sha256:") {
			outdated[container.ID] = true
			continue
		}
		tag, err := tagOf(container)
		if err != nil {
			continue
		}
		image, ok := byTag[tag]
		if ok && (image.ID != container.ImageID || c.Available(image)) {
			outdated[container.ID] = true
		}
	}
	return outdated
}
