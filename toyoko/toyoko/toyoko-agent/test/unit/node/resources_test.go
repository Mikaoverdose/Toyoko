package node_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"toyoko/toyoko/toyoko-agent/internal/node"
)

func writeJSON(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}
}

func TestImagesInUse(t *testing.T) {
	// "In use" decides what prune offers to delete, so stopped containers
	// must count too.
	d := newDocker(t, map[string]http.HandlerFunc{
		"/images/json": writeJSON(`[
			{"Id":"sha256:old","RepoTags":["<none>:<none>"],"Size":3},
			{"Id":"sha256:used","RepoTags":["redis:alpine"],"Size":5}]`),
		"/containers/json": writeJSON(`[{"Id":"c1","Names":["/cache"],"ImageID":"sha256:used","State":"exited"}]`),
	})
	images, err := d.Images(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 2 || strings.Join(images[0].UsedBy, ",") != "cache" || images[1].UsedBy == nil || len(images[1].UsedBy)+len(images[1].Tags) != 0 {
		t.Errorf("images = %+v, want redis used by cache, then the untagged one unused", images)
	}
}

func TestPruneVolumesKeepsUnlisted(t *testing.T) {
	// Deleting a volume can't be undone: only what the user confirmed may go,
	// and a volume that came into use meanwhile stays.
	var deleted []string
	remove := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if status < 300 {
				deleted = append(deleted, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			if status >= 300 {
				fmt.Fprint(w, `{"message":"volume is in use"}`)
			}
		}
	}
	d := newDocker(t, map[string]http.HandlerFunc{
		"/system/df": writeJSON(`{"Volumes":[
			{"Name":"old","UsageData":{"Size":100,"RefCount":0}},
			{"Name":"busy","UsageData":{"Size":20,"RefCount":1}},
			{"Name":"other","UsageData":{"Size":3,"RefCount":0}}]}`),
		"/volumes/old":   remove(http.StatusNoContent),
		"/volumes/other": remove(http.StatusNoContent),
		"/volumes/busy":  remove(http.StatusConflict),
	})
	result, err := d.PruneVolumes(context.Background(), []string{"old", "busy", "gone"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(deleted, ",") != "old" || result.Deleted != 1 || result.Reclaimed != 100 || strings.Join(result.Kept, ",") != "busy" {
		t.Errorf("deleted %v, result %+v; want only old deleted, busy kept, 100 bytes", deleted, result)
	}
}

func TestRemoveImageInUse(t *testing.T) {
	d := newDocker(t, map[string]http.HandlerFunc{
		"/images/redis/json": writeJSON(`{"Id":"sha256:used","RepoTags":["redis:alpine","redis:8"]}`),
		"/containers/json":   writeJSON(`[{"Id":"c1","Names":["/cache"],"ImageID":"sha256:used"}]`),
		"/images/redis:8":    func(http.ResponseWriter, *http.Request) { t.Error("untagged an image that is in use") },
	})
	if err := d.RemoveImage(context.Background(), "redis", false); !errors.Is(err, node.ErrConflict) {
		t.Errorf("err = %v, want ErrConflict", err)
	}
}

func TestPullImage(t *testing.T) {
	tests := []struct {
		name, body string
		missing    bool
	}{
		{"done", `{"status":"Downloading","id":"l1","progressDetail":{"current":5,"total":10}}` + "\n", false},
		// The registry's answer can come after the stream has started, with
		// status 200.
		{"unknown tag", `{"errorDetail":{"message":"manifest unknown"},"error":"manifest unknown"}` + "\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDocker(t, map[string]http.HandlerFunc{"/images/create": writeJSON(tt.body)})
			var steps []node.PullProgress
			err := d.PullImage(context.Background(), "redis:alpine", func(p node.PullProgress) error {
				steps = append(steps, p)
				return nil
			})
			if errors.Is(err, node.ErrNotFound) != tt.missing || (err != nil) != tt.missing {
				t.Errorf("err = %v, want missing %t", err, tt.missing)
			}
			if !tt.missing && (len(steps) != 1 || steps[0].Current != 5 || steps[0].Total != 10) {
				t.Errorf("steps = %+v", steps)
			}
		})
	}
}

func TestPruneImagesWithoutDiskUsage(t *testing.T) {
	// Docker can't measure while another image is being unpacked. The images
	// are gone all the same, so reporting a failure would be wrong.
	d := newDocker(t, map[string]http.HandlerFunc{
		"/system/df":              func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
		"/images/sha256:old/json": writeJSON(`{"Id":"sha256:old"}`),
		"/containers/json":        writeJSON(`[]`),
		"/images/sha256:old":      writeJSON(`[{"Deleted":"sha256:old"}]`),
	})
	result, err := d.PruneImages(context.Background(), []string{"sha256:old"})
	if err != nil || result.Deleted != 1 || result.Reclaimed != -1 {
		t.Errorf("result = %+v, %v; want deleted with unknown space", result, err)
	}
}
