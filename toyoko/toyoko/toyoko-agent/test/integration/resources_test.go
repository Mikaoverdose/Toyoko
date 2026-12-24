//go:build integration

package integration

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"toyoko/toyoko/toyoko-agent/internal/node"
)

func newNode(t *testing.T) *node.Docker {
	t.Helper()
	d, err := node.NewDocker()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

// These tests run on the developer's own Docker, so they only ever touch what
// they made themselves.
func TestVolumesAgainstDocker(t *testing.T) {
	t.Parallel()
	d, ctx := newNode(t), context.Background()
	const used, free = "toyoko-it-used", "toyoko-it-free"
	for _, name := range []string{used, free} {
		if err := d.CreateVolume(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	id := docker(t, "run", "-d", "-v", used+":/data", "redis:alpine")
	t.Cleanup(func() {
		docker(t, "rm", "-f", id)
		docker(t, "volume", "rm", "-f", used, free)
	})
	if err := d.CreateVolume(ctx, used); !errors.Is(err, node.ErrConflict) {
		t.Errorf("creating it again = %v, want ErrConflict", err)
	}
	volumes, err := d.Volumes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range volumes {
		if (v.Name == used && len(v.UsedBy) != 1) || (v.Name == free && len(v.UsedBy) != 0) {
			t.Errorf("volume %+v has the wrong users", v)
		}
	}
	if err := d.RemoveVolume(ctx, used); !errors.Is(err, node.ErrConflict) {
		t.Errorf("removing a volume in use = %v, want ErrConflict", err)
	}
	result, err := d.PruneVolumes(ctx, []string{used, free})
	if err != nil || result.Deleted != 1 || !slices.Equal(result.Kept, []string{used}) {
		t.Errorf("prune = %+v, %v; want only %s deleted", result, err, free)
	}
}

func TestImagesAgainstDocker(t *testing.T) {
	t.Parallel()
	d, ctx := newNode(t), context.Background()
	// A new image on top of redis:alpine, so that nothing of the user's goes.
	source := docker(t, "run", "-d", "redis:alpine", "sh", "-c", "head -c 3000000 /dev/urandom > /blob")
	t.Cleanup(func() { docker(t, "rm", "-f", source) })
	docker(t, "wait", source)
	id := docker(t, "commit", source, "toyoko-it-image:one")
	docker(t, "tag", id, "toyoko-it-image:two")
	user := docker(t, "create", "toyoko-it-image:one")

	if err := d.RemoveImage(ctx, id, false); !errors.Is(err, node.ErrConflict) {
		t.Errorf("removing an image in use = %v, want ErrConflict", err)
	}
	result, err := d.PruneImages(ctx, []string{id})
	if err != nil || result.Deleted != 0 || len(result.Kept) != 1 {
		t.Errorf("prune in use = %+v, %v; want it kept", result, err)
	}
	docker(t, "rm", user)
	result, err = d.PruneImages(ctx, []string{id})
	if err != nil || result.Deleted != 1 {
		t.Errorf("prune = %+v, %v; want it deleted with both tags", result, err)
	}
	if left := docker(t, "images", "-q", "toyoko-it-image"); left != "" {
		t.Errorf("image left: %s", left)
	}
	if err := d.PullImage(ctx, "redis:toyoko-no-such-tag", func(node.PullProgress) error { return nil }); !errors.Is(err, node.ErrNotFound) {
		t.Errorf("pulling a missing tag = %v, want ErrNotFound", err)
	}
}

func TestNetworksAgainstDocker(t *testing.T) {
	t.Parallel()
	d, ctx := newNode(t), context.Background()
	const name = "toyoko-it-network"
	if err := d.CreateNetwork(ctx, name, true); err != nil {
		t.Fatal(err)
	}
	id := docker(t, "run", "-d", "--network", name, "redis:alpine")
	t.Cleanup(func() { docker(t, "rm", "-f", id) })
	networks, err := d.Networks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(networks, func(n node.Network) bool { return n.Name == name })
	if i < 0 || !networks[i].Internal || len(networks[i].Subnets) == 0 || len(networks[i].Containers) != 1 {
		t.Fatalf("networks = %+v, want %s, internal, with one container", networks, name)
	}
	if err := d.RemoveNetwork(ctx, networks[i].ID); !errors.Is(err, node.ErrConflict) {
		t.Errorf("removing a network in use = %v, want ErrConflict", err)
	}
	if err := d.RemoveNetwork(ctx, "bridge"); !errors.Is(err, node.ErrConflict) {
		t.Errorf("removing bridge = %v, want ErrConflict", err)
	}
	docker(t, "rm", "-f", id)
	if err := d.RemoveNetwork(ctx, networks[i].ID); err != nil {
		t.Error(err)
	}
}

func TestHostAgainstDocker(t *testing.T) {
	t.Parallel()
	d, ctx := newNode(t), context.Background()
	host, err := d.Host(ctx)
	if err != nil || host.CPUs == 0 || host.Memory == 0 || host.DockerVersion == "" {
		t.Errorf("host = %+v, %v", host, err)
	}
	const name = "toyoko-it-event"
	since := time.Now()
	docker(t, "volume", "create", name)
	docker(t, "volume", "rm", name)
	// Docker's until has whole seconds.
	time.Sleep(1100 * time.Millisecond)
	events, err := d.RecentEvents(ctx, since, 100)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, e := range events {
		if e.ID == name {
			actions = append(actions, e.Action)
		}
	}
	if !slices.Equal(actions, []string{"destroy", "create"}) {
		t.Errorf("actions = %v, want destroy, then create", actions)
	}
	digest, err := d.RegistryDigest(ctx, "redis:alpine")
	if err != nil || !strings.HasPrefix(digest, "sha256:") {
		t.Errorf("digest = %q, %v", digest, err)
	}
}
