package node_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"toyoko/internal/agent/node"
)

func writeJSON(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}
}

func TestImagesInUse(t *testing.T) {
	// An image that looks unused gets deleted by hand, so stopped containers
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

func TestPruneImagesKeepsUsed(t *testing.T) {
	// An app must still be able to start again, so an image that came into use
	// after the user looked stays, with all its tags. Stopped containers count.
	var deleted []string
	remove := func(ref string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			deleted = append(deleted, ref)
			writeJSON(`[]`)(w, r)
		}
	}
	d := newDocker(t, map[string]http.HandlerFunc{
		"/images/sha256:used/json": writeJSON(`{"Id":"sha256:used","RepoTags":["redis:8","redis:alpine"]}`),
		"/images/sha256:old/json":  writeJSON(`{"Id":"sha256:old","RepoTags":["app:1","app:2"]}`),
		"/containers/json":         writeJSON(`[{"Id":"c1","Names":["/cache"],"ImageID":"sha256:used","State":"exited"}]`),
		"/images/redis:8":          remove("redis:8"),
		"/images/app:1":            remove("app:1"),
		"/images/app:2":            remove("app:2"),
	})
	result, err := d.PruneImages(context.Background(), []string{"sha256:used", "sha256:old", "sha256:gone"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Deleted != 1 || strings.Join(result.Kept, ",") != "sha256:used" || strings.Join(deleted, ",") != "app:1,app:2" {
		t.Errorf("deleted %v, result %+v; want only app deleted and redis kept", deleted, result)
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
