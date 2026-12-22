// Package api holds Toyoko's HTTP handlers. All routes live under /api/.
package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/url"

	"toyoko/internal/node"
	"toyoko/internal/projects"
)

// Node is the part of a node the API needs.
type Node interface {
	Ping(ctx context.Context) (string, error)
	Containers(ctx context.Context, project string) ([]node.Container, error)
	Container(ctx context.Context, id string) (node.ContainerDetail, error)
	ContainerAction(ctx context.Context, id, action string) error
	RemoveContainer(ctx context.Context, id string, force, volumes bool) error
	Events(ctx context.Context, fn func(node.Event) error) error
	Logs(ctx context.Context, id string, tail int, fn func(node.LogLine) error) error
	Stats(ctx context.Context, id string, fn func(node.Stats) error) error
	Exec(ctx context.Context, id, shell string, cols, rows uint) (node.Terminal, error)
}

// Server serves the HTTP API.
type Server struct {
	node     Node
	projects *projects.Manager
	log      *slog.Logger
}

// New returns an API server backed by node and the projects managed on it.
func New(node Node, projects *projects.Manager, log *slog.Logger) *Server {
	return &Server{node: node, projects: projects, log: log}
}

// Handler returns the API routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/apps", s.listApps)
	mux.HandleFunc("POST /api/apps", s.createApp)
	mux.HandleFunc("GET /api/apps/{id}", s.getApp)
	mux.HandleFunc("DELETE /api/apps/{id}", s.deleteApp)
	mux.HandleFunc("GET /api/apps/{id}/compose", s.getCompose)
	mux.HandleFunc("PUT /api/apps/{id}/compose", s.putCompose)
	mux.HandleFunc("POST /api/apps/{id}/adopt", s.adoptApp)
	mux.HandleFunc("POST /api/apps/{id}/{action}", s.appAction)
	mux.HandleFunc("GET /api/operations", s.listOperations)
	mux.HandleFunc("GET /api/operations/{id}/output", s.operationStream)
	mux.HandleFunc("GET /api/containers", s.listContainers)
	mux.HandleFunc("GET /api/containers/{id}", s.getContainer)
	mux.HandleFunc("POST /api/containers/{id}/{action}", s.containerAction)
	mux.HandleFunc("DELETE /api/containers/{id}", s.removeContainer)
	mux.HandleFunc("GET /api/containers/{id}/logs", s.containerLogs)
	mux.HandleFunc("GET /api/containers/{id}/stats", s.containerStats)
	mux.HandleFunc("GET /api/containers/{id}/terminal", s.containerTerminal)
	mux.HandleFunc("GET /api/events", s.events)
	return sameOrigin(mux)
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

// sameOrigin refuses requests that change something, and WebSocket upgrades,
// when they come from another site's page. Without it, any page open in the
// browser could stop or remove containers on this loopback server.
// Requests with no Origin header (curl, same-origin GETs) pass.
//
// The host must also be localhost or an IP address: a site can point its own
// domain at 127.0.0.1 (DNS rebinding), and then its Origin and Host match.
// Domain names can be allowed once there is a login.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		safe := r.Method == http.MethodGet || r.Method == http.MethodHead
		upgrade := r.Header.Get("Upgrade") != ""
		if origin := r.Header.Get("Origin"); origin != "" && (!safe || upgrade) {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host || !localName(u.Hostname()) {
				writeError(w, http.StatusForbidden, "cross-origin request refused")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func localName(host string) bool {
	return host == "localhost" || net.ParseIP(host) != nil
}
