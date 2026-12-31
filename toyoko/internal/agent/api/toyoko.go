package api

import (
	"errors"
	"log/slog"
	"net/http"

	"toyoko/internal/agent/node"
)

// toyokoStatus is whether Toyoko itself is up to date on this machine.
type toyokoStatus struct {
	// State is current, outdated, updating, failed, or unknown when the
	// registry has not answered yet.
	State string `json:"state"`
	// Server means that the server runs here too: updating restarts the UI.
	Server bool `json:"server"`
	// Output is what the update wrote, only when it failed.
	Output string `json:"output"`
}

func (s *Server) toyoko(w http.ResponseWriter, r *http.Request) {
	s.writeToyoko(w, r, http.StatusOK)
}

func (s *Server) writeToyoko(w http.ResponseWriter, r *http.Request, status int) {
	found, err := s.node.Toyoko(r.Context())
	if err != nil {
		s.toyokoError(w, "find toyoko", err)
		return
	}
	updater, err := s.node.Updater(r.Context())
	if err != nil {
		s.dockerError(w, "find the updater", err)
		return
	}
	images, err := s.node.Images(r.Context())
	if err != nil {
		s.dockerError(w, "list images", err)
		return
	}
	out := toyokoStatus{State: "unknown", Server: found.Server}
	outdated := len(s.updates.Outdated(found.Containers, images)) > 0
	checked := s.updates.Checked(found.Containers)
	switch {
	case updater.Running:
		out.State = "updating"
	// Once it is known to be up to date, an earlier failure doesn't matter.
	case updater.Failed && (outdated || !checked):
		out.State, out.Output = "failed", updater.Output
	case outdated:
		out.State = "outdated"
	case checked:
		out.State = "current"
	}
	writeJSON(w, status, out)
}

// checkToyoko asks the registry now, instead of at the next regular check.
func (s *Server) checkToyoko(w http.ResponseWriter, r *http.Request) {
	found, err := s.node.Toyoko(r.Context())
	if err != nil {
		s.toyokoError(w, "find toyoko", err)
		return
	}
	if err := s.updates.CheckNow(r.Context(), found.Containers); err != nil {
		s.log.Warn("check for a new toyoko", slog.Any("err", err))
		writeError(w, http.StatusBadGateway, "the image registry gave no answer, see the agent's log")
		return
	}
	s.writeToyoko(w, r, http.StatusOK)
}

// updateToyoko starts the update in a container of its own and answers at
// once: it stops this agent, and maybe the server.
func (s *Server) updateToyoko(w http.ResponseWriter, r *http.Request) {
	if len(s.projects.Running()) > 0 {
		writeError(w, http.StatusConflict, "an app is being deployed on this host; updating would interrupt it")
		return
	}
	if err := s.node.StartUpdate(r.Context()); err != nil {
		s.toyokoError(w, "update toyoko", err)
		return
	}
	s.log.Info("updating toyoko")
	s.writeToyoko(w, r, http.StatusAccepted)
}

func (s *Server) toyokoError(w http.ResponseWriter, action string, err error) {
	switch {
	case errors.Is(err, node.ErrNoContainer):
		writeError(w, http.StatusConflict, node.ErrNoContainer.Error())
	case errors.Is(err, node.ErrComposeFiles):
		s.log.Warn(action, slog.Any("err", err))
		writeError(w, http.StatusConflict, node.ErrComposeFiles.Error())
	case errors.Is(err, node.ErrConflict):
		writeError(w, http.StatusConflict, "an update is already running")
	default:
		s.dockerError(w, action, err)
	}
}
