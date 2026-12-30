// Package apps turns the containers a node reports into the Application →
// Service → Container tree the web UI shows. Its JSON mirrors
// web/src/types/app.types.ts.
package apps

import (
	"fmt"
	"net"
	"slices"
	"sort"
	"time"

	"toyoko/internal/agent/node"
	"toyoko/internal/agent/store"
)

// Health is the UI's health of a container, service or app.
type Health string

const (
	Completed   Health = "completed"
	Healthy     Health = "healthy"
	Progressing Health = "progressing"
	Degraded    Health = "degraded"
	Unknown     Health = "unknown"
)

// Container is one container in a service.
type Container struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Health Health `json:"health"`
	Status string `json:"status"`
}

// Service is one compose service and its containers.
type Service struct {
	Name       string      `json:"name"`
	Image      string      `json:"image"`
	Containers []Container `json:"containers"`
	// Update means that pulling and deploying again gives it a newer image.
	Update bool `json:"update"`
}

// Application is one compose project. The Git fields (path, branch,
// revision, target, lastSync) stay empty until a Git source exists.
type Application struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Branch   string    `json:"branch"`
	Health   Health    `json:"health"`
	Revision string    `json:"revision"`
	Target   string    `json:"target"`
	LastSync string    `json:"lastSync"`
	Method   string    `json:"method"`
	Services []Service `json:"services"`
	// Managed apps can be edited and deployed; Toyoko has their compose file.
	// Adopted ones were started outside Toyoko and keep their own folder.
	Managed bool `json:"managed"`
	Adopted bool `json:"adopted"`
	// Update is set when any service has one.
	Update bool `json:"update"`
	// Operation is the one running right now, if any.
	Operation *Operation `json:"operation"`
}

// Operation is one compose command Toyoko ran on an app.
type Operation struct {
	ID        int64        `json:"id"`
	App       string       `json:"app"`
	Action    string       `json:"action"`
	Status    store.Status `json:"status"`
	StartedAt string       `json:"startedAt"`
	// FinishedAt is empty while the operation runs.
	FinishedAt string `json:"finishedAt"`
}

// NewOperation converts a recorded operation.
func NewOperation(op store.Operation) Operation {
	out := Operation{ID: op.ID, App: op.Project, Action: op.Action, Status: op.Status, StartedAt: op.StartedAt.UTC().Format(time.RFC3339)}
	if !op.FinishedAt.IsZero() {
		out.FinishedAt = op.FinishedAt.UTC().Format(time.RFC3339)
	}
	return out
}

// ContainerDetail is what the container details drawer shows.
type ContainerDetail struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	App          string   `json:"app"`
	Service      string   `json:"service"`
	Image        string   `json:"image"`
	Health       Health   `json:"health"`
	State        string   `json:"state"`
	ExitCode     int      `json:"exitCode"`
	RestartCount int      `json:"restartCount"`
	StartedAt    string   `json:"startedAt"`
	FinishedAt   string   `json:"finishedAt"`
	Networks     []string `json:"networks"`
}

// ContainerConfig is what the drawer's Config tab shows. It is apart from
// ContainerDetail because Env often holds secrets.
type ContainerConfig struct {
	Command []string `json:"command"`
	Restart string   `json:"restart"`
	// Memory is in bytes and CPUs in cores; 0 means no limit.
	Memory int64    `json:"memory"`
	CPUs   float64  `json:"cpus"`
	Ports  []string `json:"ports"`
	Mounts []Mount  `json:"mounts"`
	Env    []EnvVar `json:"env"`
}

// Mount is a volume or a host path inside a container.
type Mount struct {
	Type     string `json:"type"`
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly"`
}

// EnvVar is one environment variable.
type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ContainerSummary is one row of the Containers page. App and Service are
// empty for standalone containers.
type ContainerSummary struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	App     string   `json:"app"`
	Service string   `json:"service"`
	Image   string   `json:"image"`
	Health  Health   `json:"health"`
	State   string   `json:"state"`
	Status  string   `json:"status"`
	Ports   []string `json:"ports"`
	Created string   `json:"created"`
}

// ContainerHealth maps Docker's state and healthcheck status to a Health.
// A container that is not running counts as degraded, even after a clean
// exit: in a long-running compose app a stopped service is a problem. Only a
// job that ran to its end is fine.
func ContainerHealth(c node.Container) Health {
	if c.Completed {
		return Completed
	}
	switch c.State {
	case "running":
		switch c.Health {
		case "starting":
			return Progressing
		case "unhealthy":
			return Degraded
		default:
			return Healthy
		}
	case "created":
		return Progressing
	case "restarting", "paused", "exited", "dead", "removing":
		return Degraded
	default:
		return Unknown
	}
}

// worse reports whether a should win over b when rolling health up: one
// degraded container makes the whole app degraded, and an app is completed
// only when all its containers are.
func worse(a, b Health) bool {
	rank := map[Health]int{Completed: 0, Healthy: 1, Unknown: 2, Progressing: 3, Degraded: 4}
	return rank[a] > rank[b]
}

// Group builds one Application per compose project, sorted by name.
// Services and containers are sorted by name too, so the UI is stable
// between refetches.
func Group(containers []node.Container) []Application {
	byProject := map[string]map[string]*Service{}
	for _, c := range containers {
		if c.Project == "" {
			continue
		}
		services := byProject[c.Project]
		if services == nil {
			services = map[string]*Service{}
			byProject[c.Project] = services
		}
		svc := services[c.Service]
		if svc == nil {
			svc = &Service{Name: c.Service, Image: c.Image}
			services[c.Service] = svc
		}
		svc.Containers = append(svc.Containers, Container{
			ID:     c.ID,
			Name:   c.Name,
			Health: ContainerHealth(c),
			Status: c.Status,
		})
	}

	apps := make([]Application, 0, len(byProject))
	for project, services := range byProject {
		app := Application{ID: project, Name: project, Method: "manual", Health: Completed}
		for _, svc := range services {
			sort.Slice(svc.Containers, func(i, j int) bool { return svc.Containers[i].Name < svc.Containers[j].Name })
			for _, c := range svc.Containers {
				if worse(c.Health, app.Health) {
					app.Health = c.Health
				}
			}
			app.Services = append(app.Services, *svc)
		}
		sort.Slice(app.Services, func(i, j int) bool { return app.Services[i].Name < app.Services[j].Name })
		apps = append(apps, app)
	}
	sort.Slice(apps, func(i, j int) bool { return apps[i].Name < apps[j].Name })
	return apps
}

// AddManaged marks the apps Toyoko manages, adds the managed ones that have no
// containers right now, and sets the operation running on each.
func AddManaged(list []Application, managed []store.Project, running map[string]store.Operation) []Application {
	for _, p := range managed {
		i := slices.IndexFunc(list, func(a Application) bool { return a.ID == p.Name })
		if i < 0 {
			i = len(list)
			list = append(list, Application{ID: p.Name, Name: p.Name, Method: "manual", Health: Unknown, Services: []Service{}})
		}
		list[i].Managed = true
		list[i].Adopted = p.Adopted
		if op, ok := running[p.Name]; ok {
			op := NewOperation(op)
			list[i].Operation = &op
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

// MarkUpdates flags the services, and their apps, that have an outdated
// container. outdated holds container IDs.
func MarkUpdates(list []Application, outdated map[string]bool) {
	for i := range list {
		for j := range list[i].Services {
			service := &list[i].Services[j]
			service.Update = slices.ContainsFunc(service.Containers, func(c Container) bool { return outdated[c.ID] })
			list[i].Update = list[i].Update || service.Update
		}
	}
}

// Detail converts an inspected container for the details drawer.
func Detail(c node.ContainerDetail) ContainerDetail {
	networks := c.Networks
	if networks == nil {
		networks = []string{}
	}
	return ContainerDetail{
		ID:           c.ID,
		Name:         c.Name,
		App:          c.Project,
		Service:      c.Service,
		Image:        c.Image,
		Health:       ContainerHealth(c.Container),
		State:        c.State,
		ExitCode:     c.ExitCode,
		RestartCount: c.RestartCount,
		StartedAt:    c.StartedAt,
		FinishedAt:   c.FinishedAt,
		Networks:     networks,
	}
}

// Config converts a container's setup for the Config tab.
func Config(c node.ContainerConfig) ContainerConfig {
	out := ContainerConfig{
		Command: append([]string{}, c.Command...),
		Restart: c.Restart,
		Memory:  c.Memory,
		CPUs:    c.CPUs,
		Ports:   formatPorts(c.Ports),
		Mounts:  make([]Mount, 0, len(c.Mounts)),
		Env:     make([]EnvVar, 0, len(c.Env)),
	}
	for _, m := range c.Mounts {
		out.Mounts = append(out.Mounts, Mount(m))
	}
	for _, e := range c.Env {
		out.Env = append(out.Env, EnvVar(e))
	}
	return out
}

// Summaries converts listed containers for the Containers page, sorted by
// name so the list is stable between refetches.
func Summaries(containers []node.Container) []ContainerSummary {
	out := make([]ContainerSummary, 0, len(containers))
	for _, c := range containers {
		out = append(out, ContainerSummary{
			ID:      c.ID,
			Name:    c.Name,
			App:     c.Project,
			Service: c.Service,
			Image:   c.Image,
			Health:  ContainerHealth(c),
			State:   c.State,
			Status:  c.Status,
			Ports:   formatPorts(c.Ports),
			Created: time.Unix(c.Created, 0).UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func formatPorts(ports []node.Port) []string {
	out := make([]string, 0, len(ports))
	for _, p := range ports {
		out = append(out, formatPort(p))
	}
	return out
}

// formatPort writes a port the way `docker ps` does: "0.0.0.0:8080->80/tcp"
// when published, "80/tcp" when only exposed.
func formatPort(p node.Port) string {
	if p.Public == 0 {
		return fmt.Sprintf("%d/%s", p.Private, p.Type)
	}
	host := fmt.Sprintf("%d", p.Public)
	if p.IP != "" {
		host = net.JoinHostPort(p.IP, host)
	}
	return fmt.Sprintf("%s->%d/%s", host, p.Private, p.Type)
}
