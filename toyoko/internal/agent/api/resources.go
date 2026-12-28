package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/distribution/reference"

	"toyoko/internal/agent/node"
)

// Images, volumes and networks. Only unused images can be deleted here, on
// purpose: volumes hold data, and networks connect apps.

// imageID matches the IDs Docker reports. Images are deleted only by ID, so a
// tag that moved meanwhile can't make a request hit another image.
var imageID = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func (s *Server) listImages(w http.ResponseWriter, r *http.Request) {
	images, err := s.node.Images(r.Context())
	if err != nil {
		s.dockerError(w, "list images", err)
		return
	}
	type image struct {
		node.Image
		// Update means that the registry has a newer version of a tag.
		Update bool `json:"update"`
	}
	out := make([]image, 0, len(images))
	for _, i := range images {
		out = append(out, image{Image: i, Update: s.updates.Available(i)})
	}
	writeJSON(w, http.StatusOK, out)
}

// pullImage pulls ?ref= and streams the progress. Closing the socket cancels
// the pull.
func (s *Server) pullImage(w http.ResponseWriter, r *http.Request) {
	named, err := reference.ParseDockerRef(r.URL.Query().Get("ref"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "not a valid image name")
		return
	}
	ref := reference.FamiliarString(named)
	s.stream(w, r, "pull", func(ctx context.Context, send func(any) error) error {
		err := s.node.PullImage(ctx, ref, func(p node.PullProgress) error { return send(p) })
		if errors.Is(err, node.ErrNotFound) {
			s.log.Warn("pull image", slog.Any("err", err))
			return streamError("image not found, or it needs a registry login")
		}
		if err == nil {
			s.log.Info("pull image", slog.String("image", ref))
		}
		return err
	})
}

// pruneImages deletes the unused images the user picked.
func (s *Server) pruneImages(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if !readBody(w, r, &body) {
		return
	}
	for _, id := range body.IDs {
		if !imageID.MatchString(id) {
			writeError(w, http.StatusBadRequest, "not an image ID")
			return
		}
	}
	result, err := s.node.PruneImages(r.Context(), body.IDs)
	if err != nil {
		s.dockerError(w, "prune images", err)
		return
	}
	s.log.Info("prune images", slog.Int("deleted", result.Deleted), slog.Int("kept", len(result.Kept)))
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) listVolumes(w http.ResponseWriter, r *http.Request) {
	volumes, err := s.node.Volumes(r.Context())
	if err != nil {
		s.dockerError(w, "list volumes", err)
		return
	}
	writeJSON(w, http.StatusOK, volumes)
}

// volumeSizes returns bytes by volume name. It is separate from the list
// because Docker needs long to add them up.
func (s *Server) volumeSizes(w http.ResponseWriter, r *http.Request) {
	sizes, err := s.node.VolumeSizes(r.Context())
	if err != nil {
		s.dockerError(w, "volume sizes", err)
		return
	}
	writeJSON(w, http.StatusOK, sizes)
}

func (s *Server) createVolume(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !readBody(w, r, &body) || !newName(w, body.Name) {
		return
	}
	s.resourceResult(w, "create volume", body.Name, "a volume with this name already exists", s.node.CreateVolume(r.Context(), body.Name))
}

func (s *Server) listNetworks(w http.ResponseWriter, r *http.Request) {
	networks, err := s.node.Networks(r.Context())
	if err != nil {
		s.dockerError(w, "list networks", err)
		return
	}
	writeJSON(w, http.StatusOK, networks)
}

func (s *Server) createNetwork(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Internal bool   `json:"internal"`
	}
	if !readBody(w, r, &body) || !newName(w, body.Name) {
		return
	}
	s.resourceResult(w, "create network", body.Name, "a network with this name already exists", s.node.CreateNetwork(r.Context(), body.Name, body.Internal))
}

func newName(w http.ResponseWriter, name string) bool {
	if !validID.MatchString(name) {
		writeError(w, http.StatusBadRequest, "name must start with a letter or number and use only letters, numbers, ., - and _")
		return false
	}
	return true
}

// resourceResult answers 204 when made, and 409 when the name is taken.
func (s *Server) resourceResult(w http.ResponseWriter, action, name, conflict string, err error) {
	switch {
	case err == nil:
		s.log.Info(action, slog.String("name", name))
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, node.ErrConflict):
		s.log.Warn(action, slog.Any("err", err))
		writeError(w, http.StatusConflict, conflict)
	default:
		s.dockerError(w, action, err)
	}
}
