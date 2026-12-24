package node

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/moby/moby/client"
)

// Host describes the machine Docker runs on.
type Host struct {
	Name          string `json:"name"`
	OS            string `json:"os"`
	Kernel        string `json:"kernel"`
	Arch          string `json:"arch"`
	DockerVersion string `json:"dockerVersion"`
	CPUs          int    `json:"cpus"`
	// Memory is the total, in bytes.
	Memory int64 `json:"memory"`
}

// DiskUse is how much disk one kind of thing takes, in bytes.
type DiskUse struct {
	Count       int64 `json:"count"`
	Size        int64 `json:"size"`
	Reclaimable int64 `json:"reclaimable"`
}

// Disk is what `docker system df` shows.
type Disk struct {
	Images     DiskUse `json:"images"`
	Containers DiskUse `json:"containers"`
	Volumes    DiskUse `json:"volumes"`
	BuildCache DiskUse `json:"buildCache"`
}

// Host returns facts about the machine.
func (d *Docker) Host(ctx context.Context) (Host, error) {
	res, err := d.client.Info(ctx, client.InfoOptions{})
	if err != nil {
		return Host{}, fmt.Errorf("docker info: %w", err)
	}
	return Host{
		Name:          res.Info.Name,
		OS:            res.Info.OperatingSystem,
		Kernel:        res.Info.KernelVersion,
		Arch:          res.Info.Architecture,
		DockerVersion: res.Info.ServerVersion,
		CPUs:          res.Info.NCPU,
		Memory:        res.Info.MemTotal,
	}, nil
}

// Disk adds up Docker's disk use. Docker walks every volume, so this can take
// long.
func (d *Docker) Disk(ctx context.Context) (Disk, error) {
	u, err := d.client.DiskUsage(ctx, client.DiskUsageOptions{Containers: true, Images: true, Volumes: true, BuildCache: true})
	if err != nil {
		return Disk{}, fmt.Errorf("disk usage: %w", err)
	}
	return Disk{
		Images:     DiskUse{u.Images.TotalCount, u.Images.TotalSize, u.Images.Reclaimable},
		Containers: DiskUse{u.Containers.TotalCount, u.Containers.TotalSize, u.Containers.Reclaimable},
		Volumes:    DiskUse{u.Volumes.TotalCount, u.Volumes.TotalSize, u.Volumes.Reclaimable},
		BuildCache: DiskUse{u.BuildCache.TotalCount, u.BuildCache.TotalSize, u.BuildCache.Reclaimable},
	}, nil
}

// echoes are events that only repeat what another one says: stopping a
// container also reports kill, stop and a disconnect from each network.
var echoes = map[string]bool{"kill": true, "stop": true, "connect": true, "disconnect": true, "tag": true}

// RecentEvents returns up to limit events since then, newest first. Docker
// itself only remembers the last few hundred.
func (d *Docker) RecentEvents(ctx context.Context, since time.Time, limit int) ([]Event, error) {
	recent := []Event{}
	err := d.events(ctx, client.EventsListOptions{
		Since: strconv.FormatInt(since.Unix(), 10),
		Until: strconv.FormatInt(time.Now().Unix(), 10),
	}, func(e Event) error {
		if !echoes[e.Action] {
			recent = append(recent, e)
		}
		return nil
	})
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	slices.Reverse(recent)
	return recent[:min(len(recent), limit)], nil
}

// RegistryDigest asks an image's registry which digest its tag has now.
func (d *Docker) RegistryDigest(ctx context.Context, ref string) (string, error) {
	res, err := d.client.DistributionInspect(ctx, ref, client.DistributionInspectOptions{})
	if err != nil {
		return "", fmt.Errorf("look up %s: %w", ref, err)
	}
	return res.Descriptor.Digest.String(), nil
}
