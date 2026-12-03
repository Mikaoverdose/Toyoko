package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeNode stands in for Docker so handlers can be tested without a daemon.
type fakeNode struct {
	version string
	err     error
}

func (f *fakeNode) Ping(context.Context) (string, error) { return f.version, f.err }

func newTestServer(node *fakeNode) http.Handler {
	return New(node, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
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
