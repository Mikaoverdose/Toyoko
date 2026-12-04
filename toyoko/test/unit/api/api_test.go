package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"toyoko/internal/api"
	"toyoko/internal/node"
)

// fakeNode stands in for Docker so handlers can be tested without a daemon.
type fakeNode struct {
	version    string
	err        error
	containers []node.Container
	details    map[string]node.ContainerDetail
	// actionErr is returned by ContainerAction and RemoveContainer.
	actionErr error
	// calls records the actions that reached the node, e.g. "stop w1" or
	// "remove w1 force=true volumes=false".
	calls []string
	// events feeds Events; closing it makes Events return eventsErr.
	events    chan node.Event
	eventsErr error
	// eventsDone is closed when Events returns, so tests can check the
	// Docker subscription ends with the socket.
	eventsDone chan struct{}
}

func (f *fakeNode) Events(ctx context.Context, fn func(node.Event) error) error {
	defer close(f.eventsDone)
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-f.events:
			if !ok {
				return f.eventsErr
			}
			if err := fn(e); err != nil {
				return err
			}
		}
	}
}

func (f *fakeNode) ContainerAction(_ context.Context, id, action string) error {
	f.calls = append(f.calls, action+" "+id)
	return f.actionErr
}

func (f *fakeNode) RemoveContainer(_ context.Context, id string, force, volumes bool) error {
	f.calls = append(f.calls, fmt.Sprintf("remove %s force=%t volumes=%t", id, force, volumes))
	return f.actionErr
}

func (f *fakeNode) Ping(context.Context) (string, error) { return f.version, f.err }

func (f *fakeNode) Containers(_ context.Context, project string) ([]node.Container, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []node.Container
	for _, c := range f.containers {
		if project == "" || c.Project == project {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeNode) Container(_ context.Context, id string) (node.ContainerDetail, error) {
	if f.err != nil {
		return node.ContainerDetail{}, f.err
	}
	d, ok := f.details[id]
	if !ok {
		return node.ContainerDetail{}, node.ErrNotFound
	}
	return d, nil
}

func newTestServer(node *fakeNode) http.Handler {
	return api.New(node, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func get(t *testing.T, h http.Handler, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("GET %s: Content-Type = %q, want application/json", path, ct)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("GET %s: decode body %q: %v", path, rec.Body.String(), err)
	}
	return rec.Code, body
}

func TestHealth(t *testing.T) {
	// The UI shows "Connected" only on 200, so a dead daemon must not look
	// healthy, and its raw error text must not leak to the browser.
	tests := []struct {
		name       string
		node       fakeNode
		wantStatus int
		wantBody   map[string]any
	}{
		{"docker up", fakeNode{version: "1.51"}, http.StatusOK, map[string]any{"docker": "1.51"}},
		{"docker down", fakeNode{err: errors.New("dial unix /var/run/docker.sock: connect: no such file")}, http.StatusServiceUnavailable, map[string]any{"error": "docker unreachable"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := get(t, newTestServer(&tt.node), "/api/health")
			if status != tt.wantStatus {
				t.Errorf("status = %d, want %d", status, tt.wantStatus)
			}
			if len(body) != len(tt.wantBody) {
				t.Fatalf("body = %v, want %v", body, tt.wantBody)
			}
			for k, v := range tt.wantBody {
				if body[k] != v {
					t.Errorf("body[%q] = %v, want %v", k, body[k], v)
				}
			}
		})
	}
}
