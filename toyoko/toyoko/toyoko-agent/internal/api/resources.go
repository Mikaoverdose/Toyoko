package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/distribution/reference"

	"toyoko/toyoko/toyoko-agent/internal/node"
)

// Images, volumes and networks. They share their rules: 404 when gone, 409
// when something uses them.

// imageID matches the IDs Docker reports. Images are addressed only by ID, so
// a tag that moved meanwhile can't make a request hit another image.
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

// removeImage deletes an image and its tags; ?force=true also when a stopped
// container uses it.
func (s *Server) removeImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !imageID.MatchString(id) {
		writeError(w, http.StatusNotFound, "image not found")
		return
	}
	force, err := queryBool(r, "force")
	if err != nil {
		writeError(w, http.StatusBadRequest, "force must be true or false")
		return
	}
	s.resourceResult(w, "remove image", id, "image not found", "a container uses this image", s.node.RemoveImage(r.Context(), id, force))
}

// pruneImages deletes the unused images the user confirmed.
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
	s.pruneResult(w, "prune images", result, err)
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
	s.resourceResult(w, "create volume", body.Name, "", "a volume with this name already exists", s.node.CreateVolume(r.Context(), body.Name))
}

func (s *Server) removeVolume(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("id")
	if !validID.MatchString(name) {
		writeError(w, http.StatusNotFound, "volume not found")
		return
	}
	s.resourceResult(w, "remove volume", name, "volume not found", "a container uses this volume; remove the container first", s.node.RemoveVolume(r.Context(), name))
}

// pruneVolumes deletes the unused volumes the user confirmed.
func (s *Server) pruneVolumes(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Names []string `json:"names"`
	}
	if !readBody(w, r, &body) {
		return
	}
	for _, name := range body.Names {
		if !validID.MatchString(name) {
			writeError(w, http.StatusBadRequest, "not a volume name")
			return
		}
	}
	result, err := s.node.PruneVolumes(r.Context(), body.Names)
	s.pruneResult(w, "prune volumes", result, err)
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
	s.resourceResult(w, "create network", body.Name, "", "a network with this name already exists", s.node.CreateNetwork(r.Context(), body.Name, body.Internal))
}

func (s *Server) removeNetwork(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "network not found")
		return
	}
	s.resourceResult(w, "remove network", id, "network not found", "containers use this network, or it belongs to Docker", s.node.RemoveNetwork(r.Context(), id))
}

func newName(w http.ResponseWriter, name string) bool {
	if !validID.MatchString(name) {
		writeError(w, http.StatusBadRequest, "name must start with a letter or number and use only letters, numbers, ., - and _")
		return false
	}
	return true
}

func (s *Server) resourceResult(w http.ResponseWriter, action, name, missing, conflict string, err error) {
	switch {
	case err == nil:
		s.log.Info(action, slog.String("name", name))
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, node.ErrNotFound):
		writeError(w, http.StatusNotFound, missing)
	case errors.Is(err, node.ErrConflict):
		s.log.Warn(action, slog.Any("err", err))
		writeError(w, http.StatusConflict, conflict)
	default:
		s.dockerError(w, action, err)
	}
}

func (s *Server) pruneResult(w http.ResponseWriter, action string, result node.Pruned, err error) {
	if err != nil {
		s.dockerError(w, action, err)
		return
	}
	s.log.Info(action, slog.Int("deleted", result.Deleted), slog.Int64("reclaimed", result.Reclaimed))
	writeJSON(w, http.StatusOK, result)
}
