package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"toyoko/internal/agent/node"
)

func doBody(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func do(h http.Handler, method, path string, header map[string]string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	req.Host = "127.0.0.1:8080"
	for k, v := range header {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	h.ServeHTTP(rec, req)
	return rec
}

func TestContainerActions(t *testing.T) {
	// Only allowlisted actions on well-formed IDs may reach Docker: the socket
	// is root-equivalent, so anything else is refused before the node sees it.
	tests := []struct {
		name      string
		method    string
		path      string
		actionErr error
		want      int
		wantCall  string
	}{
		{"start", "POST", "/api/containers/w1/start", nil, 204, "start w1"},
		{"restart", "POST", "/api/containers/a1/restart", nil, 204, "restart a1"},
		{"unpause", "POST", "/api/containers/a1/unpause", nil, 204, "unpause a1"},
		// Toyoko must not be able to take a container away.
		{"stop", "POST", "/api/containers/a1/stop", nil, 404, ""},
		{"kill", "POST", "/api/containers/a1/kill", nil, 404, ""},
		{"pause", "POST", "/api/containers/a1/pause", nil, 404, ""},
		{"remove", "DELETE", "/api/containers/a1", nil, 405, ""},
		{"action not allowlisted", "POST", "/api/containers/a1/exec", nil, 404, ""},
		{"action case must match", "POST", "/api/containers/a1/RESTART", nil, 404, ""},
		{"invalid id", "POST", "/api/containers/..a1/restart", nil, 404, ""},
		{"GET is not an action", "GET", "/api/containers/a1/restart", nil, 405, ""},
		{"container gone", "POST", "/api/containers/zz/restart", node.ErrNotFound, 404, "restart zz"},
		{"state conflict", "POST", "/api/containers/w1/unpause", fmt.Errorf("x: %w", node.ErrConflict), 409, "unpause w1"},
		{"docker failure", "POST", "/api/containers/a1/restart", fmt.Errorf("dial unix /var/run/docker.sock"), 502, "restart a1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := &fakeNode{actionErr: tt.actionErr}
			rec := do(newTestServer(t, n), tt.method, tt.path, nil)
			if rec.Code != tt.want {
				t.Errorf("%s %s = %d (%s), want %d", tt.method, tt.path, rec.Code, rec.Body.String(), tt.want)
			}
			if got := strings.Join(n.calls, ";"); got != tt.wantCall {
				t.Errorf("node calls = %q, want %q", got, tt.wantCall)
			}
			if tt.want == 502 && strings.Contains(rec.Body.String(), "docker.sock") {
				t.Errorf("body leaks Docker detail: %s", rec.Body.String())
			}
		})
	}
}
