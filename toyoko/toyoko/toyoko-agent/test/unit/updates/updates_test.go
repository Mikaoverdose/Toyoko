package updates_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"toyoko/toyoko/toyoko-agent/internal/node"
	"toyoko/toyoko/toyoko-agent/internal/updates"
)

type fakeNode struct {
	images   []node.Image
	registry map[string]string
	asked    []string
}

func (f *fakeNode) Images(context.Context) ([]node.Image, error) { return f.images, nil }

func (f *fakeNode) RegistryDigest(_ context.Context, ref string) (string, error) {
	f.asked = append(f.asked, ref)
	if digest, ok := f.registry[ref]; ok {
		return digest, nil
	}
	return "", errors.New("unauthorized")
}

func TestOutdated(t *testing.T) {
	n := &fakeNode{
		images: []node.Image{
			{ID: "current", Tags: []string{"redis:latest"}, Digests: []string{"redis@sha256:new"}},
			{ID: "old", Tags: []string{"ghost:6"}, Digests: []string{"ghost@sha256:old"}},
			{ID: "private", Tags: []string{"me/secret:1"}, Digests: []string{"me/secret@sha256:x"}},
			{ID: "built", Tags: []string{"shop-api:latest"}},
		},
		registry: map[string]string{"redis:latest": "sha256:new", "ghost:6": "sha256:newer", "shop-api:latest": "sha256:someone-elses"},
	}
	c := updates.New(n, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.Check(context.Background())
	for _, ref := range n.asked {
		// A name used only on this host may belong to a stranger on Docker Hub.
		if ref == "shop-api:latest" {
			t.Error("asked a registry about an image built on the host")
		}
	}

	tests := []struct {
		name      string
		container node.Container
		want      bool
	}{
		{"same digest", node.Container{Image: "redis", ImageID: "current"}, false},
		{"full name of the same image", node.Container{Image: "docker.io/library/redis:latest", ImageID: "current"}, false},
		{"registry has a newer one", node.Container{Image: "ghost:6", ImageID: "old"}, true},
		{"registry gives no answer", node.Container{Image: "me/secret:1", ImageID: "private"}, false},
		{"built here", node.Container{Image: "shop-api", ImageID: "built"}, false},
		// The new image was pulled but the container was not recreated.
		{"tag moved on", node.Container{Image: "sha256:abc", ImageID: "sha256:abc"}, true},
		{"tag moved on, name still shown", node.Container{Image: "redis", ImageID: "previous"}, true},
		{"pinned by digest", node.Container{Image: "redis@sha256:" + "0000000000000000000000000000000000000000000000000000000000000000", ImageID: "x"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.container.ID = "c"
			if got := c.Outdated([]node.Container{tt.container}, n.images)["c"]; got != tt.want {
				t.Errorf("outdated = %t, want %t", got, tt.want)
			}
		})
	}

	// After pulling, the image must stop asking for an update at once, not at
	// the next check hours later.
	pulled := node.Image{Tags: []string{"ghost:6"}, Digests: []string{"ghost@sha256:newer"}}
	if c.Available(pulled) {
		t.Error("still offers the update that was just pulled")
	}
}
