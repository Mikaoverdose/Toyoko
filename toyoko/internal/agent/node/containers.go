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

// Container is one container, in a compose project or standalone.
type Container struct {
	ID      string
	Name    string
	Project string
	Service string
	// Image is the name the container was made from, or an ID when that name
	// now belongs to another image.
	Image   string
	ImageID string
	// State is Docker's state: created, running, paused, restarting,
	// removing, exited or dead.
	State string
	// Health is the healthcheck status: none, starting, healthy, unhealthy,
	// or empty when Docker does not report one.
	Health string
	// Completed means that it ran to its end without an error, like a database
	// migration, and Docker is not meant to keep it running.
	Completed bool
	// Status is Docker's human-readable status, e.g. "Up 2 hours".
	Status string
	// Created is when the container was created, in Unix seconds.
	Created int64
	Ports   []Port
}

// Port is one published or exposed container port.
type Port struct {
	// IP is the host address the port is bound to, empty when not published.
	IP      string
	Private uint16
	// Public is the host port, 0 when not published.
	Public uint16
	// Type is tcp, udp or sctp.
	Type string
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

// Containers lists every container, running or not, compose or standalone.
// With project set, only that project's containers are returned.
func (d *Docker) Containers(ctx context.Context, project string) ([]Container, error) {
	opts := client.ContainerListOptions{All: true}
	if project != "" {
		opts.Filters = make(client.Filters).Add("label", ProjectLabel+"="+project)
	}
	res, err := d.client.ContainerList(ctx, opts)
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
			ImageID: c.ImageID,
			State:   string(c.State),
			Status:  c.Status,
			Created: c.Created,
		}
		for _, p := range c.Ports {
			port := Port{Private: p.PrivatePort, Public: p.PublicPort, Type: p.Type}
			if p.IP.IsValid() {
				port.IP = p.IP.String()
			}
			item.Ports = append(item.Ports, port)
		}
		if len(c.Names) > 0 {
			item.Name = strings.TrimPrefix(c.Names[0], "/")
		}
		if c.Health != nil {
			item.Health = string(c.Health.Status)
		} else {
			item.Health = statusHealth(c.Status)
		}
		// The list has no restart policy. Few containers get here, so asking
		// for each is cheap.
		if item.State == "exited" && strings.HasPrefix(c.Status, "Exited (0)") {
			inspected, err := d.Container(ctx, c.ID)
			// It may have been deleted since it was listed.
			if err != nil && !errors.Is(err, ErrNotFound) {
				return nil, err
			}
			item.Completed = inspected.Completed
		}
		containers = append(containers, item)
	}
	return containers, nil
}

// statusHealth finds the health in a status like "Up 2 hours (unhealthy)":
// Docker before version 29 has it nowhere else in the container list.
func statusHealth(status string) string {
	switch {
	case strings.HasSuffix(status, "(unhealthy)"):
		return "unhealthy"
	case strings.HasSuffix(status, "(healthy)"):
		return "healthy"
	case strings.HasSuffix(status, "(health: starting)"):
		return "starting"
	default:
		return ""
	}
}

// Container inspects one container by ID or name.
func (d *Docker) Container(ctx context.Context, id string) (ContainerDetail, error) {
	c, err := d.inspect(ctx, id)
	if err != nil {
		return ContainerDetail{}, err
	}
	return detail(c), nil
}

func (d *Docker) inspect(ctx context.Context, id string) (container.InspectResponse, error) {
	res, err := d.client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return container.InspectResponse{}, ErrNotFound
	}
	if err != nil {
		return container.InspectResponse{}, fmt.Errorf("inspect container %s: %w", id, err)
	}
	return res.Container, nil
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
		d.Completed = s.Status == container.StateExited && s.ExitCode == 0 && c.HostConfig != nil &&
			(c.HostConfig.RestartPolicy.IsNone() || c.HostConfig.RestartPolicy.IsOnFailure())
	}
	if c.NetworkSettings != nil {
		for name := range c.NetworkSettings.Networks {
			d.Networks = append(d.Networks, name)
		}
		sort.Strings(d.Networks)
	}
	return d
}

// ErrConflict is returned when Docker refuses an action because of the
// container's state, e.g. removing a running container without force.
var ErrConflict = errors.New("conflict")

// ContainerAction runs start, stop, restart, kill or unpause on a container.
// Any other action is an error.
func (d *Docker) ContainerAction(ctx context.Context, id, action string) error {
	var err error
	switch action {
	case "start":
		_, err = d.client.ContainerStart(ctx, id, client.ContainerStartOptions{})
	case "stop":
		_, err = d.client.ContainerStop(ctx, id, client.ContainerStopOptions{})
	case "restart":
		_, err = d.client.ContainerRestart(ctx, id, client.ContainerRestartOptions{})
	case "kill":
		_, err = d.client.ContainerKill(ctx, id, client.ContainerKillOptions{})
	case "unpause":
		_, err = d.client.ContainerUnpause(ctx, id, client.ContainerUnpauseOptions{})
	default:
		return fmt.Errorf("unknown container action %q", action)
	}
	return containerErr(err, action, id)
}

// RemoveContainer deletes a container. force stops it first if it is
// running; volumes also removes its anonymous volumes.
func (d *Docker) RemoveContainer(ctx context.Context, id string, force, volumes bool) error {
	_, err := d.client.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: force, RemoveVolumes: volumes})
	return containerErr(err, "remove", id)
}

func containerErr(err error, action, id string) error {
	switch {
	case err == nil:
		return nil
	case cerrdefs.IsNotFound(err):
		return ErrNotFound
	case cerrdefs.IsConflict(err):
		return fmt.Errorf("%s container %s: %w: %v", action, id, ErrConflict, err)
	default:
		return fmt.Errorf("%s container %s: %w", action, id, err)
	}
}
