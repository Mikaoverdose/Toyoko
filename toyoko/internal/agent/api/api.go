// Package api holds the agent's HTTP handlers. All routes live under /api/.
// Only the server reaches them, through the agent's connection, and it has
// checked the login and the request's origin before.
package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"toyoko/internal/agent/node"
	"toyoko/internal/agent/projects"
	"toyoko/internal/agent/updates"
)

// Node is the part of a node the API needs.
type Node interface {
	Ping(ctx context.Context) (string, error)
	Containers(ctx context.Context, project string) ([]node.Container, error)
	Container(ctx context.Context, id string) (node.ContainerDetail, error)
	ContainerConfig(ctx context.Context, id string) (node.ContainerConfig, error)
	ContainerAction(ctx context.Context, id, action string) error
	RemoveContainer(ctx context.Context, id string, force, volumes bool) error
	Events(ctx context.Context, fn func(node.Event) error) error
	Logs(ctx context.Context, id string, tail int, fn func(node.LogLine) error) error
	Stats(ctx context.Context, id string, fn func(node.Stats) error) error
	Exec(ctx context.Context, id, shell string, cols, rows uint) (node.Terminal, error)
	Images(ctx context.Context) ([]node.Image, error)
	PruneImages(ctx context.Context, ids []string) (node.Pruned, error)
	Volumes(ctx context.Context) ([]node.Volume, error)
	VolumeSizes(ctx context.Context) (map[string]int64, error)
	CreateVolume(ctx context.Context, name string) error
	Networks(ctx context.Context) ([]node.Network, error)
	CreateNetwork(ctx context.Context, name string, internal bool) error
	Host(ctx context.Context) (node.Host, error)
	Disk(ctx context.Context) (node.Disk, error)
	RecentEvents(ctx context.Context, since time.Time, limit int) ([]node.Event, error)
	Toyoko(ctx context.Context) (node.Toyoko, error)
	StartUpdate(ctx context.Context) error
	Updater(ctx context.Context) (node.Updater, error)
}

// Server serves the HTTP API.
type Server struct {
	node     Node
	projects *projects.Manager
	updates  *updates.Checker
	log      *slog.Logger
}

// New returns an API server backed by node and the projects managed on it.
func New(node Node, projects *projects.Manager, updates *updates.Checker, log *slog.Logger) *Server {
	return &Server{node: node, projects: projects, updates: updates, log: log}
}

// Handler returns the API routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/apps", s.listApps)
	mux.HandleFunc("POST /api/apps", s.createApp)
	mux.HandleFunc("GET /api/apps/{id}", s.getApp)
	mux.HandleFunc("GET /api/apps/{id}/compose", s.getCompose)
	mux.HandleFunc("PUT /api/apps/{id}/compose", s.putCompose)
	mux.HandleFunc("POST /api/apps/{id}/adopt", s.adoptApp)
	mux.HandleFunc("POST /api/apps/{id}/{action}", s.appAction)
	mux.HandleFunc("GET /api/operations", s.listOperations)
	mux.HandleFunc("GET /api/operations/{id}/output", s.operationStream)
	mux.HandleFunc("GET /api/containers", s.listContainers)
	mux.HandleFunc("GET /api/containers/{id}", s.getContainer)
	mux.HandleFunc("GET /api/containers/{id}/config", s.getContainerConfig)
	mux.HandleFunc("POST /api/containers/{id}/{action}", s.containerAction)
	mux.HandleFunc("DELETE /api/containers/{id}", s.removeContainer)
	mux.HandleFunc("GET /api/containers/{id}/logs", s.containerLogs)
	mux.HandleFunc("GET /api/containers/{id}/stats", s.containerStats)
	mux.HandleFunc("GET /api/containers/{id}/terminal", s.containerTerminal)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("GET /api/events/recent", s.recentEvents)
	mux.HandleFunc("GET /api/host", s.host)
	mux.HandleFunc("GET /api/host/disk", s.disk)
	mux.HandleFunc("GET /api/toyoko", s.toyoko)
	mux.HandleFunc("POST /api/toyoko/check", s.checkToyoko)
	mux.HandleFunc("POST /api/toyoko/update", s.updateToyoko)
	mux.HandleFunc("GET /api/images", s.listImages)
	mux.HandleFunc("POST /api/images/prune", s.pruneImages)
	mux.HandleFunc("GET /api/volumes", s.listVolumes)
	mux.HandleFunc("GET /api/volumes/sizes", s.volumeSizes)
	mux.HandleFunc("POST /api/volumes", s.createVolume)
	mux.HandleFunc("GET /api/networks", s.listNetworks)
	mux.HandleFunc("POST /api/networks", s.createNetwork)
	return mux
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	version, err := s.node.Ping(r.Context())
	if err != nil {
		s.log.Warn("health check failed", slog.Any("err", err))
		writeError(w, http.StatusServiceUnavailable, "docker unreachable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"docker": version})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		// Headers are already sent, so the client only sees a cut-off body.
		slog.Warn("write json response", slog.Any("err", err))
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
