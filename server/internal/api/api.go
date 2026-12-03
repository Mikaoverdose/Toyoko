// Package api holds Toyoko's HTTP handlers. All routes live under /api/.
package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
)

// Node is the part of a node the API needs.
type Node interface {
	Ping(ctx context.Context) (string, error)
}

// Server serves the HTTP API.
type Server struct {
	node Node
	log  *slog.Logger
}

// New returns an API server backed by node.
func New(node Node, log *slog.Logger) *Server {
	return &Server{node: node, log: log}
}

// Handler returns the API routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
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
