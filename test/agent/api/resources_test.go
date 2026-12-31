package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"toyoko/internal/agent/node"
)

func (f *fakeNode) call(format string, args ...any) error {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
	return f.actionErr
}

func (f *fakeNode) Images(context.Context) ([]node.Image, error) { return f.images, f.err }

func (f *fakeNode) PruneImages(_ context.Context, ids []string) (node.Pruned, error) {
	return node.Pruned{Deleted: len(ids), Kept: []string{}}, f.call("prune images %s", strings.Join(ids, ","))
}

func (f *fakeNode) Volumes(context.Context) ([]node.Volume, error) { return []node.Volume{}, f.err }

func (f *fakeNode) VolumeSizes(context.Context) (map[string]int64, error) {
	return map[string]int64{"data": 3}, f.err
}

func (f *fakeNode) CreateVolume(_ context.Context, name string) error {
	return f.call("create volume %s", name)
}

func (f *fakeNode) Networks(context.Context) ([]node.Network, error) { return []node.Network{}, f.err }

func (f *fakeNode) CreateNetwork(_ context.Context, name string, internal bool) error {
	return f.call("create network %s internal=%t", name, internal)
}

func (f *fakeNode) RegistryDigest(context.Context, string) (string, error) {
	if f.digest == "" {
		return "", errors.New("get https://registry.internal/v2/: unauthorized")
	}
	return f.digest, nil
}

func (f *fakeNode) Host(context.Context) (node.Host, error) { return node.Host{Name: "vps"}, f.err }

func (f *fakeNode) Disk(context.Context) (node.Disk, error) { return node.Disk{}, f.err }

func (f *fakeNode) RecentEvents(context.Context, time.Time, int) ([]node.Event, error) {
	return nil, f.err
}

func TestResourceActions(t *testing.T) {
	id := "sha256:" + strings.Repeat("a", 64)
	conflict := fmt.Errorf("x: %w", node.ErrConflict)
	tests := []struct {
		name, method, path, body string
		actionErr                error
		want                     int
		wantCall                 string
	}{
		{"prune images", "POST", "/api/images/prune", `{"ids":["` + id + `"]}`, nil, 200, "prune images " + id},
		// A tag could have moved to another image since the user looked.
		{"prune images by tag", "POST", "/api/images/prune", `{"ids":["redis"]}`, nil, 400, ""},
		{"prune fails", "POST", "/api/images/prune", `{"ids":["` + id + `"]}`, errors.New("dial unix /var/run/docker.sock"), 502, "prune images " + id},
		// Toyoko must not be able to delete anything but unused images.
		{"remove volume", "DELETE", "/api/volumes/data", "", nil, 404, ""},
		{"prune volumes", "POST", "/api/volumes/prune", `{"names":["a"]}`, nil, 404, ""},
		{"remove network", "DELETE", "/api/networks/n1", "", nil, 404, ""},
		{"create volume", "POST", "/api/volumes", `{"name":"data"}`, nil, 204, "create volume data"},
		// A path as a name would make Docker bind-mount a host folder.
		{"volume name is a path", "POST", "/api/volumes", `{"name":"/etc"}`, nil, 400, ""},
		{"volume exists", "POST", "/api/volumes", `{"name":"data"}`, conflict, 409, "create volume data"},
		{"create network", "POST", "/api/networks", `{"name":"lan","internal":true}`, nil, 204, "create network lan internal=true"},
		{"docker failure", "POST", "/api/networks", `{"name":"lan"}`, errors.New("dial unix /var/run/docker.sock"), 502, "create network lan internal=false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := &fakeNode{actionErr: tt.actionErr}
			rec := doBody(newTestServer(t, n), tt.method, tt.path, tt.body)
			if rec.Code != tt.want {
				t.Errorf("%s %s = %d (%s), want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
			if got := strings.Join(n.calls, ";"); got != tt.wantCall {
				t.Errorf("node calls = %q, want %q", got, tt.wantCall)
			}
			if strings.Contains(rec.Body.String(), "docker.sock") {
				t.Errorf("body leaks Docker detail: %s", rec.Body)
			}
		})
	}
}

func TestResourceLists(t *testing.T) {
	// The UI maps over the lists; null would crash it.
	h := newTestServer(t, &fakeNode{images: []node.Image{}})
	for _, path := range []string{"/api/images", "/api/volumes", "/api/networks", "/api/events/recent"} {
		if code, body := getRaw(t, h, path); code != http.StatusOK || strings.TrimSpace(body) != "[]" {
			t.Errorf("GET %s = %d %s, want []", path, code, body)
		}
	}
	if code, body := get(t, h, "/api/volumes/sizes"); code != 200 || body["data"] != float64(3) {
		t.Errorf("sizes = %d %v", code, body)
	}
}
