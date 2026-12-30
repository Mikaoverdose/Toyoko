package api

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"toyoko/internal/agent/apps"
	"toyoko/internal/agent/node"
	"toyoko/internal/agent/store"
)

// validID matches compose project names and Docker container IDs or names.
// Anything else is rejected before it reaches Docker.
var validID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func (s *Server) listApps(w http.ResponseWriter, r *http.Request) {
	if list, ok := s.apps(w, r, ""); ok {
		writeJSON(w, http.StatusOK, list)
	}
}

// apps returns every app, or only the one named project. An app exists while
// it has containers or Toyoko manages it. On failure it answers the request.
func (s *Server) apps(w http.ResponseWriter, r *http.Request, project string) ([]apps.Application, bool) {
	containers, err := s.node.Containers(r.Context(), project)
	if err != nil {
		s.dockerError(w, "list apps", err)
		return nil, false
	}
	managed, err := s.projects.List(r.Context())
	if err != nil {
		s.projectError(w, "list apps", err)
		return nil, false
	}
	if project != "" {
		managed = slices.DeleteFunc(managed, func(p store.Project) bool { return p.Name != project })
	}
	images, err := s.node.Images(r.Context())
	if err != nil {
		s.dockerError(w, "list apps", err)
		return nil, false
	}
	list := apps.AddManaged(apps.Group(containers), managed, s.projects.Running())
	apps.MarkUpdates(list, s.updates.Outdated(containers, images))
	return list, true
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	found, ok := s.apps(w, r, id)
	if !ok {
		return
	}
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

func (s *Server) getContainerConfig(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "container not found")
		return
	}
	c, err := s.node.ContainerConfig(r.Context(), id)
	if errors.Is(err, node.ErrNotFound) {
		writeError(w, http.StatusNotFound, "container not found")
		return
	}
	if err != nil {
		s.dockerError(w, "get container config", err)
		return
	}
	writeJSON(w, http.StatusOK, apps.Config(c))
}

// containerActions are the only actions the API forwards to Docker.
var containerActions = map[string]bool{
	"start": true, "stop": true, "restart": true,
	"kill": true, "unpause": true,
}

func (s *Server) containerAction(w http.ResponseWriter, r *http.Request) {
	id, action := r.PathValue("id"), r.PathValue("action")
	if !containerActions[action] {
		writeError(w, http.StatusNotFound, "unknown action")
		return
	}
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "container not found")
		return
	}
	s.containerResult(w, "container "+action, id, s.node.ContainerAction(r.Context(), id, action))
}

// removeContainer deletes a container. ?force=true removes a running one;
// ?volumes=true also removes its anonymous volumes.
func (s *Server) removeContainer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "container not found")
		return
	}
	force, err1 := queryBool(r, "force")
	volumes, err2 := queryBool(r, "volumes")
	if err1 != nil || err2 != nil {
		writeError(w, http.StatusBadRequest, "force and volumes must be true or false")
		return
	}
	s.containerResult(w, "remove container", id, s.node.RemoveContainer(r.Context(), id, force, volumes))
}

// containerResult answers a container action: 204 when done, 404 when the
// container is gone, 409 when its state does not allow the action.
func (s *Server) containerResult(w http.ResponseWriter, action, id string, err error) {
	switch {
	case err == nil:
		s.log.Info(action, slog.String("container", id))
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, node.ErrNotFound):
		writeError(w, http.StatusNotFound, "container not found")
	case errors.Is(err, node.ErrConflict):
		s.log.Warn(action, slog.String("container", id), slog.Any("err", err))
		writeError(w, http.StatusConflict, "container state does not allow this action")
	default:
		s.dockerError(w, action, err)
	}
}

func queryBool(r *http.Request, key string) (bool, error) {
	v := r.URL.Query().Get(key)
	if v == "" {
		return false, nil
	}
	return strconv.ParseBool(v)
}

// dockerError logs the real cause and sends the browser a safe message.
func (s *Server) dockerError(w http.ResponseWriter, action string, err error) {
	s.log.Error(action, slog.Any("err", err))
	writeError(w, http.StatusBadGateway, "docker request failed")
}
