package node

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

// Volume is one volume on the host.
type Volume struct {
	Name   string `json:"name"`
	Driver string `json:"driver"`
	// Project is the compose project it belongs to, empty for others.
	Project string `json:"app"`
	// Anonymous volumes were made by Docker for a container and have a
	// random name.
	Anonymous bool `json:"anonymous"`
	// Created is RFC 3339, empty when the driver does not say.
	Created string `json:"created"`
	// UsedBy names the containers that mount it, running or not.
	UsedBy []string `json:"usedBy"`
}

const anonymousLabel = "com.docker.volume.anonymous"

// Volumes lists every volume. Sizes are separate, see VolumeSizes.
func (d *Docker) Volumes(ctx context.Context) ([]Volume, error) {
	res, err := d.client.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list volumes: %w", err)
	}
	containers, err := d.client.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	usedBy := map[string][]string{}
	for _, c := range containers.Items {
		for _, m := range c.Mounts {
			if m.Type == mount.TypeVolume {
				usedBy[m.Name] = append(usedBy[m.Name], containerName(c.Names))
			}
		}
	}
	volumes := make([]Volume, 0, len(res.Items))
	for _, v := range res.Items {
		_, anonymous := v.Labels[anonymousLabel]
		volumes = append(volumes, Volume{
			Name:      v.Name,
			Driver:    v.Driver,
			Project:   v.Labels[ProjectLabel],
			Anonymous: anonymous,
			Created:   v.CreatedAt,
			UsedBy:    slices.Compact(sorted(usedBy[v.Name])),
		})
	}
	slices.SortFunc(volumes, func(a, b Volume) int { return strings.Compare(a.Name, b.Name) })
	return volumes, nil
}

// VolumeSizes returns each volume's size in bytes. Docker walks every file to
// find out, so this can take long. Volumes of unknown size are left out.
func (d *Docker) VolumeSizes(ctx context.Context) (map[string]int64, error) {
	usage, err := d.client.DiskUsage(ctx, client.DiskUsageOptions{Volumes: true, Verbose: true})
	if err != nil {
		return nil, fmt.Errorf("volume disk usage: %w", err)
	}
	sizes := make(map[string]int64, len(usage.Volumes.Items))
	for _, v := range usage.Volumes.Items {
		if v.UsageData != nil && v.UsageData.Size >= 0 {
			sizes[v.Name] = v.UsageData.Size
		}
	}
	return sizes, nil
}

// CreateVolume makes an empty local volume. Docker answers with the existing
// volume when the name is taken, so that is checked first.
func (d *Docker) CreateVolume(ctx context.Context, name string) error {
	if _, err := d.client.VolumeInspect(ctx, name, client.VolumeInspectOptions{}); err == nil {
		return fmt.Errorf("create volume %s: %w: exists", name, ErrConflict)
	}
	_, err := d.client.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name})
	return resourceErr(err, "create volume", name)
}
