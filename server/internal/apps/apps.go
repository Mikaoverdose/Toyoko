// Package apps turns the containers a node reports into the Application →
// Service → Container tree the web UI shows. Its JSON mirrors
// web/src/types/app.types.ts.
package apps

import (
	"sort"

	"toyoko/internal/node"
)

// Health is the UI's health of a container, service or app.
type Health string

const (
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

// ContainerHealth maps Docker's state and healthcheck status to a Health.
// A container that is not running counts as degraded, even after a clean
// exit: in a long-running compose app a stopped service is a problem.
func ContainerHealth(state, health string) Health {
	switch state {
	case "running":
		switch health {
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
// degraded container makes the whole app degraded.
func worse(a, b Health) bool {
	rank := map[Health]int{Healthy: 0, Unknown: 1, Progressing: 2, Degraded: 3}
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
			Health: ContainerHealth(c.State, c.Health),
			Status: c.Status,
		})
	}

	apps := make([]Application, 0, len(byProject))
	for project, services := range byProject {
		app := Application{ID: project, Name: project, Method: "manual", Health: Healthy}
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
		Health:       ContainerHealth(c.State, c.Health),
		State:        c.State,
		ExitCode:     c.ExitCode,
		RestartCount: c.RestartCount,
		StartedAt:    c.StartedAt,
		FinishedAt:   c.FinishedAt,
		Networks:     networks,
	}
}
