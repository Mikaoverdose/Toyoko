package api

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"toyoko/internal/apps"
	"toyoko/internal/node"
)

// validID matches compose project names and Docker container IDs or names.
// Anything else is rejected before it reaches Docker.
var validID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func (s *Server) listApps(w http.ResponseWriter, r *http.Request) {
	containers, err := s.node.Containers(r.Context(), "")
	if err != nil {
		s.dockerError(w, "list apps", err)
		return
	}
	writeJSON(w, http.StatusOK, apps.Group(containers))
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	containers, err := s.node.Containers(r.Context(), id)
	if err != nil {
		s.dockerError(w, "get app", err)
		return
	}
	// Until apps are registered from Git, an app exists while it has containers.
	found := apps.Group(containers)
	if len(found) != 1 || found[0].ID != id {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	writeJSON(w, http.StatusOK, found[0])
}

func (s *Server) listContainers(w http.ResponseWriter, r *http.Request) {
	containers, err := s.node.Containers(r.Context(), "")
	if err != nil {
		s.dockerError(w, "list containers", err)
		return
	}
	writeJSON(w, http.StatusOK, apps.Summaries(containers))
}

func (s *Server) getContainer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "container not found")
		return
	}
	c, err := s.node.Container(r.Context(), id)
	if errors.Is(err, node.ErrNotFound) {
		writeError(w, http.StatusNotFound, "container not found")
		return
	}
	if err != nil {
		s.dockerError(w, "get container", err)
		return
	}
	writeJSON(w, http.StatusOK, apps.Detail(c))
}

// dockerError logs the real cause and sends the browser a safe message.
func (s *Server) dockerError(w http.ResponseWriter, action string, err error) {
	s.log.Error(action, slog.Any("err", err))
	writeError(w, http.StatusBadGateway, "docker request failed")
}
