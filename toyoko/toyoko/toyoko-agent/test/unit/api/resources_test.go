package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"toyoko/toyoko/toyoko-agent/internal/node"
)

func (f *fakeNode) call(format string, args ...any) error {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
	return f.actionErr
}

func (f *fakeNode) Images(context.Context) ([]node.Image, error) { return f.images, f.err }

func (f *fakeNode) PullImage(_ context.Context, ref string, fn func(node.PullProgress) error) error {
	if err := f.call("pull %s", ref); err != nil {
		return err
	}
	return fn(node.PullProgress{Layer: "l1", Status: "Downloading", Current: 5, Total: 10})
}

func (f *fakeNode) RemoveImage(_ context.Context, id string, force bool) error {
	return f.call("remove image %s force=%t", id, force)
}

func (f *fakeNode) PruneImages(_ context.Context, ids []string) (node.Pruned, error) {
	return node.Pruned{Deleted: len(ids), Kept: []string{}, Reclaimed: 7}, f.call("prune images %s", strings.Join(ids, ","))
}

func (f *fakeNode) Volumes(context.Context) ([]node.Volume, error) { return []node.Volume{}, f.err }

func (f *fakeNode) VolumeSizes(context.Context) (map[string]int64, error) {
	return map[string]int64{"data": 3}, f.err
}

func (f *fakeNode) CreateVolume(_ context.Context, name string) error {
	return f.call("create volume %s", name)
}

func (f *fakeNode) RemoveVolume(_ context.Context, name string) error {
	return f.call("remove volume %s", name)
}

func (f *fakeNode) PruneVolumes(_ context.Context, names []string) (node.Pruned, error) {
	return node.Pruned{Deleted: len(names), Kept: []string{}}, f.call("prune volumes %s", strings.Join(names, ","))
}

func (f *fakeNode) Networks(context.Context) ([]node.Network, error) { return []node.Network{}, f.err }

func (f *fakeNode) CreateNetwork(_ context.Context, name string, internal bool) error {
	return f.call("create network %s internal=%t", name, internal)
}

func (f *fakeNode) RemoveNetwork(_ context.Context, id string) error {
	return f.call("remove network %s", id)
}

func (f *fakeNode) RegistryDigest(context.Context, string) (string, error) { return "", f.err }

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
		{"remove image", "DELETE", "/api/images/" + id, "", nil, 204, "remove image " + id + " force=false"},
		{"force remove image", "DELETE", "/api/images/" + id + "?force=true", "", nil, 204, "remove image " + id + " force=true"},
		{"image in use", "DELETE", "/api/images/" + id, "", conflict, 409, "remove image " + id + " force=false"},
		// A tag could have moved to another image since the user looked.
		{"image by tag", "DELETE", "/api/images/redis", "", nil, 404, ""},
		{"prune images", "POST", "/api/images/prune", `{"ids":["` + id + `"]}`, nil, 200, "prune images " + id},
		{"prune images by tag", "POST", "/api/images/prune", `{"ids":["redis"]}`, nil, 400, ""},
		{"create volume", "POST", "/api/volumes", `{"name":"data"}`, nil, 204, "create volume data"},
		// A path as a name would make Docker bind-mount a host folder.
		{"volume name is a path", "POST", "/api/volumes", `{"name":"/etc"}`, nil, 400, ""},
		{"volume exists", "POST", "/api/volumes", `{"name":"data"}`, conflict, 409, "create volume data"},
		{"remove volume", "DELETE", "/api/volumes/data", "", nil, 204, "remove volume data"},
		{"volume in use", "DELETE", "/api/volumes/data", "", conflict, 409, "remove volume data"},
		{"volume gone", "DELETE", "/api/volumes/data", "", node.ErrNotFound, 404, "remove volume data"},
		{"prune volumes", "POST", "/api/volumes/prune", `{"names":["a","b"]}`, nil, 200, "prune volumes a,b"},
		{"prune bad volume", "POST", "/api/volumes/prune", `{"names":["../a"]}`, nil, 400, ""},
		{"create network", "POST", "/api/networks", `{"name":"lan","internal":true}`, nil, 204, "create network lan internal=true"},
		{"remove network", "DELETE", "/api/networks/n1", "", nil, 204, "remove network n1"},
		{"network in use", "DELETE", "/api/networks/n1", "", conflict, 409, "remove network n1"},
		{"docker failure", "DELETE", "/api/networks/n1", "", errors.New("dial unix /var/run/docker.sock"), 502, "remove network n1"},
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

func TestPullImage(t *testing.T) {
	ctx := testContext(t)
	n := &fakeNode{}
	conn := dial(t, ctx, n, "/api/images/pull?ref=redis")
	var step node.PullProgress
	if err := wsjson.Read(ctx, conn, &step); err != nil || step.Current != 5 || step.Total != 10 {
		t.Fatalf("progress = %+v, %v", step, err)
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Errorf("end = %v, want a normal close", err)
	}
	// Without a tag Docker would pull every tag of the repository.
	if got := strings.Join(n.calls, ";"); got != "pull redis:latest" {
		t.Errorf("calls = %q", got)
	}

	conn = dial(t, ctx, &fakeNode{actionErr: fmt.Errorf("x: %w", node.ErrNotFound)}, "/api/images/pull?ref=nope")
	var end websocket.CloseError
	if _, _, err := conn.Read(ctx); !errors.As(err, &end) || !strings.Contains(end.Reason, "image not found") {
		t.Errorf("missing image = %v, want the reason", err)
	}
	if code, _ := get(t, newTestServer(t, n), "/api/images/pull?ref=Not%20Valid"); code != 400 {
		t.Errorf("invalid name = %d, want 400", code)
	}
}
