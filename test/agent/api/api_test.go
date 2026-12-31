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
	"path/filepath"
	"strings"
	"testing"

	"toyoko/internal/agent/api"
	"toyoko/internal/agent/node"
	"toyoko/internal/agent/projects"
	"toyoko/internal/agent/store"
	"toyoko/internal/agent/updates"
)

// fakeNode stands in for Docker so handlers can be tested without a daemon.
type fakeNode struct {
	version    string
	err        error
	containers []node.Container
	details    map[string]node.ContainerDetail
	configs    map[string]node.ContainerConfig
	images     []node.Image
	// actionErr is returned by everything that changes something.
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
	// logs and stats feed Logs and Stats the same way; streamDone is closed
	// when either returns. tail is the tail Logs was asked for.
	logs       chan node.LogLine
	stats      chan node.Stats
	streamErr  error
	streamDone chan struct{}
	tail       int
	// terminal is returned by Exec, which records its arguments in calls.
	terminal node.Terminal
	// own is Toyoko itself; ownErr is why it can't be found.
	own     node.Toyoko
	ownErr  error
	updater node.Updater
	// digest is what the registry has for every tag, "" for no answer.
	digest string
	// deploying, when set, keeps Compose running until it is closed.
	deploying chan struct{}
}

func (f *fakeNode) Toyoko(context.Context) (node.Toyoko, error) { return f.own, f.ownErr }

func (f *fakeNode) Updater(context.Context) (node.Updater, error) { return f.updater, nil }

func (f *fakeNode) StartUpdate(context.Context) error {
	f.calls = append(f.calls, "update toyoko")
	if f.actionErr == nil {
		f.updater = node.Updater{Running: true}
	}
	return f.actionErr
}

func (f *fakeNode) Logs(ctx context.Context, _ string, tail int, fn func(node.LogLine) error) error {
	defer close(f.streamDone)
	f.tail = tail
	return feed(ctx, f.logs, f.streamErr, fn)
}

func (f *fakeNode) Stats(ctx context.Context, _ string, fn func(node.Stats) error) error {
	defer close(f.streamDone)
	return feed(ctx, f.stats, f.streamErr, fn)
}

func (f *fakeNode) Exec(_ context.Context, id, shell string, cols, rows uint) (node.Terminal, error) {
	f.calls = append(f.calls, fmt.Sprintf("exec %s %s %dx%d", id, shell, cols, rows))
	return f.terminal, f.actionErr
}

func (f *fakeNode) Events(ctx context.Context, fn func(node.Event) error) error {
	defer close(f.eventsDone)
	return feed(ctx, f.events, f.eventsErr, fn)
}

// feed passes items to fn until ctx ends or items is closed, which returns
// endErr, the way the real node's streams behave.
func feed[T any](ctx context.Context, items <-chan T, endErr error, fn func(T) error) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case item, ok := <-items:
			if !ok {
				return endErr
			}
			if err := fn(item); err != nil {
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

func (f *fakeNode) ContainerConfig(_ context.Context, id string) (node.ContainerConfig, error) {
	if f.err != nil {
		return node.ContainerConfig{}, f.err
	}
	c, ok := f.configs[id]
	if !ok {
		return node.ContainerConfig{}, node.ErrNotFound
	}
	return c, nil
}

func (f *fakeNode) Compose(_ context.Context, p node.ComposeProject, out io.Writer, args ...string) error {
	if f.deploying != nil {
		<-f.deploying
	}
	fmt.Fprintf(out, "compose %s %s\n", p.Name, strings.Join(args, " "))
	return nil
}

func (f *fakeNode) ComposeOrigin(context.Context, string) (node.ComposeOrigin, error) {
	return node.ComposeOrigin{}, node.ErrNotFound
}

// newTestServer returns the API on a fake node, with its own empty store.
func newTestServer(t *testing.T, n *fakeNode) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	dir := t.TempDir()
	db, err := store.Open(t.Context(), filepath.Join(dir, "toyoko.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	manager, err := projects.New(t.Context(), db, n, filepath.Join(dir, "projects"), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Close)
	return api.New(n, manager, updates.New(n, log), log).Handler()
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
			status, body := get(t, newTestServer(t, &tt.node), "/api/health")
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
