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

// RemoveVolume deletes a volume and its data. It returns ErrConflict while a
// container uses it, running or not; Docker has no way to force that.
func (d *Docker) RemoveVolume(ctx context.Context, name string) error {
	_, err := d.client.VolumeRemove(ctx, name, client.VolumeRemoveOptions{})
	return resourceErr(err, "remove volume", name)
}

// PruneVolumes deletes the volumes with these names. Docker's own prune
// deletes whatever is unused at that moment, which could be the data of an
// app that was taken down after the user looked at the list.
func (d *Docker) PruneVolumes(ctx context.Context, names []string) (Pruned, error) {
	sizes, err := d.VolumeSizes(ctx)
	if err != nil {
		return Pruned{}, err
	}
	var reclaimed int64
	result, err := prune(names, func(name string) error {
		err := d.RemoveVolume(ctx, name)
		if err == nil {
			reclaimed += sizes[name]
		}
		return err
	})
	result.Reclaimed = reclaimed
	return result, err
}
