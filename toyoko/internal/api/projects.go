package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"

	"toyoko/internal/apps"
	"toyoko/internal/projects"
	"toyoko/internal/store"
)

const (
	// maxProjectBody is far above any real compose file and .env.
	maxProjectBody  = 1 << 20
	operationsLimit = 20
)

// projectFiles is a compose file and its .env as the editor exchanges them.
type projectFiles struct {
	Compose string `json:"compose"`
	Env     string `json:"env"`
	// Version is echoed back when saving, to notice changes made on disk.
	Version string `json:"version"`
}

// operationOutput is one message of an operation's output stream: the output
// since the previous message and the operation's current state.
type operationOutput struct {
	Operation apps.Operation `json:"operation"`
	Output    string         `json:"output"`
}

// createApp saves a new compose project. It does not start it.
func (s *Server) createApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
		projectFiles
	}
	if !readBody(w, r, &body) {
		return
	}
	if err := s.projects.Create(r.Context(), body.Name, body.Compose, body.Env); err != nil {
		s.projectError(w, "create app", err)
		return
	}
	s.log.Info("app created", slog.String("app", body.Name))
	writeJSON(w, http.StatusCreated, map[string]string{"id": body.Name})
}

// adoptApp makes an app that was started outside Toyoko manageable.
func (s *Server) adoptApp(w http.ResponseWriter, r *http.Request) {
	id, ok := appID(w, r)
	if !ok {
		return
	}
	if err := s.projects.Adopt(r.Context(), id); err != nil {
		s.projectError(w, "adopt app", err)
		return
	}
	s.log.Info("app adopted", slog.String("app", id))
	w.WriteHeader(http.StatusNoContent)
}

// getCompose returns an app's files. They hold secrets, so unlike other GETs
// this one checks the host: a page that rebound its own domain to this server
// could read the answer, and browsers send no Origin with such a request.
func (s *Server) getCompose(w http.ResponseWriter, r *http.Request) {
	id, ok := appID(w, r)
	if !ok {
		return
	}
	if !localName(hostname(r.Host)) {
		writeError(w, http.StatusForbidden, "open Toyoko through localhost or its IP address to see compose files")
		return
	}
	files, err := s.projects.Files(r.Context(), id)
	if err != nil {
		s.projectError(w, "read compose file", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, projectFiles{Compose: files.Compose, Env: files.Env, Version: files.Version})
}

// putCompose saves an app's files. It does not deploy them.
func (s *Server) putCompose(w http.ResponseWriter, r *http.Request) {
	id, ok := appID(w, r)
	if !ok {
		return
	}
	var body projectFiles
	if !readBody(w, r, &body) {
		return
	}
	err := s.projects.Update(r.Context(), id, projects.Files{Compose: body.Compose, Env: body.Env, Version: body.Version})
	if err != nil {
		s.projectError(w, "save compose file", err)
		return
	}
	s.log.Info("compose file saved", slog.String("app", id))
	w.WriteHeader(http.StatusNoContent)
}

// appAction starts up, down, restart or pull and answers with the operation,
// whose output can then be streamed.
func (s *Server) appAction(w http.ResponseWriter, r *http.Request) {
	id, ok := appID(w, r)
	if !ok {
		return
	}
	op, err := s.projects.Start(r.Context(), id, r.PathValue("action"))
	s.operationResult(w, "start operation", op, err)
}

// deleteApp takes an app down and forgets it; ?volumes=true also removes its
// volumes.
func (s *Server) deleteApp(w http.ResponseWriter, r *http.Request) {
	id, ok := appID(w, r)
	if !ok {
		return
	}
	volumes, err := queryBool(r, "volumes")
	if err != nil {
		writeError(w, http.StatusBadRequest, "volumes must be true or false")
		return
	}
	op, err := s.projects.Delete(r.Context(), id, volumes)
	s.operationResult(w, "delete app", op, err)
}

func (s *Server) operationResult(w http.ResponseWriter, action string, op store.Operation, err error) {
	if err != nil {
		s.projectError(w, action, err)
		return
	}
	writeJSON(w, http.StatusAccepted, apps.NewOperation(op))
}

// listOperations returns the newest operations, of one app with ?app=.
func (s *Server) listOperations(w http.ResponseWriter, r *http.Request) {
	ops, err := s.projects.Operations(r.Context(), r.URL.Query().Get("app"), operationsLimit)
	if err != nil {
		s.projectError(w, "list operations", err)
		return
	}
	out := make([]apps.Operation, 0, len(ops))
	for _, op := range ops {
		out = append(out, apps.NewOperation(op))
	}
	writeJSON(w, http.StatusOK, out)
}

// operationStream streams an operation's output until it is over. For one
// that already is, it sends the recorded output.
func (s *Server) operationStream(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "operation not found")
		return
	}
	s.stream(w, r, "operation", func(ctx context.Context, send func(any) error) error {
		return s.projects.Watch(ctx, id, func(op store.Operation, output string) error {
			return send(operationOutput{Operation: apps.NewOperation(op), Output: output})
		})
	})
}

func appID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "app not found")
		return "", false
	}
	return id, true
}

func readBody(w http.ResponseWriter, r *http.Request, into any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxProjectBody)).Decode(into)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "the files are larger than 1 MiB")
	case err != nil:
		writeError(w, http.StatusBadRequest, "invalid request body")
	}
	return err == nil
}

// projectError shows the user problems they can act on, and logs the rest.
func (s *Server) projectError(w http.ResponseWriter, action string, err error) {
	var problem *projects.Error
	if !errors.As(err, &problem) {
		s.log.Error(action, slog.Any("err", err))
		writeError(w, http.StatusInternalServerError, "request failed, see the server log")
		return
	}
	s.log.Warn(action, slog.Any("err", err))
	status := http.StatusBadRequest
	switch problem.Kind {
	case projects.ErrNotFound:
		status = http.StatusNotFound
	case projects.ErrConflict:
		status = http.StatusConflict
	}
	writeError(w, status, problem.Message)
}

func hostname(hostport string) string {
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return host
	}
	return hostport
}
