package node

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/client"
)

// Image is one image on the host.
type Image struct {
	ID string `json:"id"`
	// Tags are its names, e.g. "redis:alpine". Untagged images have none.
	Tags []string `json:"tags"`
	Size int64    `json:"size"`
	// Created is when it was built, in Unix seconds.
	Created int64 `json:"created"`
	// UsedBy names the containers made from it, running or not.
	UsedBy []string `json:"usedBy"`
	// Digests are the registry digests it was pulled as, e.g.
	// "redis@sha256:…". Images built on the host have none.
	Digests []string `json:"-"`
}

// Pruned is what a prune did.
type Pruned struct {
	Deleted int `json:"deleted"`
	// Kept has the IDs of what Docker refused to delete, e.g. because a
	// container started using it after the user looked.
	Kept []string `json:"kept"`
}

// PullProgress is one step of an image pull. Layer is empty for messages
// about the whole image; Total is 0 when Docker does not know the size.
type PullProgress struct {
	Layer   string `json:"layer"`
	Status  string `json:"status"`
	Current int64  `json:"current"`
	Total   int64  `json:"total"`
}

// Images lists every image, without the intermediate layers of builds.
func (d *Docker) Images(ctx context.Context) ([]Image, error) {
	list, err := d.imageList(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := d.client.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	usedBy := map[string][]string{}
	for _, c := range containers.Items {
		usedBy[c.ImageID] = append(usedBy[c.ImageID], containerName(c.Names))
	}
	images := make([]Image, 0, len(list))
	for _, i := range list {
		images = append(images, Image{
			ID:      i.ID,
			Tags:    realNames(i.RepoTags),
			Size:    i.Size,
			Created: i.Created,
			UsedBy:  sorted(usedBy[i.ID]),
			Digests: realNames(i.RepoDigests),
		})
	}
	slices.SortFunc(images, func(a, b Image) int {
		// Untagged images go last.
		if (len(a.Tags) == 0) != (len(b.Tags) == 0) {
			return len(b.Tags) - len(a.Tags)
		}
		return strings.Compare(strings.Join(a.Tags, " ")+a.ID, strings.Join(b.Tags, " ")+b.ID)
	})
	return images, nil
}

// realNames drops the "<none>:<none>" that older daemons report.
func realNames(names []string) []string {
	return sorted(slices.DeleteFunc(slices.Clone(names), func(name string) bool { return strings.Contains(name, "<none>") }))
}

// sorted never returns nil, so it is an empty array in JSON.
func sorted(values []string) []string {
	out := append([]string{}, values...)
	slices.Sort(out)
	return out
}

func containerName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.TrimPrefix(names[0], "/")
}

// PullImage downloads an image and calls fn with each step. It returns
// ErrNotFound when the image does not exist or needs a login; registries
// don't say which. When ctx ends, the pull is cancelled.
func (d *Docker) PullImage(ctx context.Context, ref string, fn func(PullProgress) error) error {
	res, err := d.client.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return pullErr(ref, err)
	}
	defer res.Close()
	for message, err := range res.JSONMessages(ctx) {
		if err != nil {
			return pullErr(ref, err)
		}
		if message.Error != nil {
			return pullErr(ref, message.Error)
		}
		step := PullProgress{Layer: message.ID, Status: message.Status}
		if message.Progress != nil {
			step.Current, step.Total = message.Progress.Current, message.Progress.Total
		}
		if err := fn(step); err != nil {
			return err
		}
	}
	return nil
}

func pullErr(ref string, err error) error {
	var remote *jsonstream.Error
	missing := cerrdefs.IsNotFound(err) || cerrdefs.IsUnauthorized(err) || cerrdefs.IsPermissionDenied(err)
	if errors.As(err, &remote) {
		// Errors inside the stream only have a text.
		missing = strings.Contains(remote.Message, "not found") || strings.Contains(remote.Message, "manifest unknown") ||
			strings.Contains(remote.Message, "denied") || strings.Contains(remote.Message, "unauthorized")
	}
	if missing {
		return fmt.Errorf("pull %s: %w: %v", ref, ErrNotFound, err)
	}
	return fmt.Errorf("pull %s: %w", ref, err)
}

// PruneImages deletes the images with these IDs, except those that a container
// uses, running or not. Unlike Docker's own prune it never touches an image
// the user was not shown.
func (d *Docker) PruneImages(ctx context.Context, ids []string) (Pruned, error) {
	defer d.images.forget()
	result := Pruned{Kept: []string{}}
	for _, id := range ids {
		switch err := d.removeImage(ctx, id); {
		case err == nil:
			result.Deleted++
		case errors.Is(err, ErrConflict):
			result.Kept = append(result.Kept, id)
		case !errors.Is(err, ErrNotFound): // already gone is fine
			return result, err
		}
	}
	return result, nil
}

// removeImage deletes an image with all its tags. It returns ErrConflict when
// a container uses it.
func (d *Docker) removeImage(ctx context.Context, id string) error {
	info, err := d.client.ImageInspect(ctx, id)
	if err != nil {
		return resourceErr(err, "inspect image", id)
	}
	containers, err := d.client.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	for _, c := range containers.Items {
		if c.ImageID == info.ID {
			return fmt.Errorf("remove image %s: %w: used by %s", id, ErrConflict, containerName(c.Names))
		}
	}
	// Docker deletes an image with several tags by ID only with force, which
	// would also ignore a container created since the check above. Removing
	// tag by tag deletes the image with the last one, and still refuses then.
	refs := realNames(info.RepoTags)
	if len(refs) == 0 {
		refs = []string{info.ID}
	}
	for _, ref := range refs {
		if _, err := d.client.ImageRemove(ctx, ref, client.ImageRemoveOptions{PruneChildren: true}); err != nil {
			return resourceErr(err, "remove image", ref)
		}
	}
	return nil
}

// resourceErr maps Docker's errors about images, volumes and networks.
func resourceErr(err error, action, name string) error {
	switch {
	case err == nil:
		return nil
	case cerrdefs.IsNotFound(err):
		return ErrNotFound
	case cerrdefs.IsConflict(err), cerrdefs.IsPermissionDenied(err):
		// Networks in use and predefined networks answer "forbidden".
		return fmt.Errorf("%s %s: %w: %v", action, name, ErrConflict, err)
	default:
		return fmt.Errorf("%s %s: %w", action, name, err)
	}
}
