package node

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// Compose labels that tie a container to its app and service.
const (
	ProjectLabel = "com.docker.compose.project"
	ServiceLabel = "com.docker.compose.service"
)

// ErrNotFound is returned when a container does not exist.
var ErrNotFound = errors.New("not found")

// Container is one container that belongs to a compose project.
type Container struct {
	ID      string
	Name    string
	Project string
	Service string
	Image   string
	// State is Docker's state: created, running, paused, restarting,
	// removing, exited or dead.
	State string
	// Health is the healthcheck status: none, starting, healthy, unhealthy,
	// or empty when Docker does not report one.
	Health string
	// Status is Docker's human-readable status, e.g. "Up 2 hours".
	Status string
}

// ContainerDetail is a container with the fields the details drawer needs.
type ContainerDetail struct {
	Container
	ExitCode     int
	RestartCount int
	StartedAt    string
	FinishedAt   string
	Networks     []string
}

// Containers lists every container with a compose project label, running or
// not. With project set, only that project's containers are returned.
func (d *Docker) Containers(ctx context.Context, project string) ([]Container, error) {
	label := ProjectLabel
	if project != "" {
		label += "=" + project
	}
	res, err := d.client.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", label),
	})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	containers := make([]Container, 0, len(res.Items))
	for _, c := range res.Items {
		item := Container{
			ID:      c.ID,
			Project: c.Labels[ProjectLabel],
			Service: c.Labels[ServiceLabel],
			Image:   c.Image,
			State:   string(c.State),
			Status:  c.Status,
		}
		if len(c.Names) > 0 {
			item.Name = strings.TrimPrefix(c.Names[0], "/")
		}
		if c.Health != nil {
			item.Health = string(c.Health.Status)
		}
		containers = append(containers, item)
	}
	return containers, nil
}

// Container inspects one container by ID or name.
func (d *Docker) Container(ctx context.Context, id string) (ContainerDetail, error) {
	res, err := d.client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return ContainerDetail{}, ErrNotFound
	}
	if err != nil {
		return ContainerDetail{}, fmt.Errorf("inspect container %s: %w", id, err)
	}
	return detail(res.Container), nil
}

func detail(c container.InspectResponse) ContainerDetail {
	d := ContainerDetail{
		Container: Container{
			ID:   c.ID,
			Name: strings.TrimPrefix(c.Name, "/"),
		},
		RestartCount: c.RestartCount,
	}
	if c.Config != nil {
		d.Project = c.Config.Labels[ProjectLabel]
		d.Service = c.Config.Labels[ServiceLabel]
		d.Image = c.Config.Image
	}
	if s := c.State; s != nil {
		d.State = string(s.Status)
		d.ExitCode = s.ExitCode
		d.StartedAt = s.StartedAt
		d.FinishedAt = s.FinishedAt
		if s.Health != nil {
			d.Health = string(s.Health.Status)
		}
	}
	if c.NetworkSettings != nil {
		for name := range c.NetworkSettings.Networks {
			d.Networks = append(d.Networks, name)
		}
		sort.Strings(d.Networks)
	}
	return d
}
