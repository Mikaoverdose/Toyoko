package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"toyoko/internal/node"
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
		{"stop", "POST", "/api/containers/a1/stop", nil, 204, "stop a1"},
		{"restart", "POST", "/api/containers/a1/restart", nil, 204, "restart a1"},
		{"kill", "POST", "/api/containers/a1/kill", nil, 204, "kill a1"},
		{"pause", "POST", "/api/containers/a1/pause", nil, 204, "pause a1"},
		{"unpause", "POST", "/api/containers/a1/unpause", nil, 204, "unpause a1"},
		{"action not allowlisted", "POST", "/api/containers/a1/exec", nil, 404, ""},
		{"action case must match", "POST", "/api/containers/a1/STOP", nil, 404, ""},
		{"invalid id", "POST", "/api/containers/..a1/stop", nil, 404, ""},
		{"GET is not an action", "GET", "/api/containers/a1/stop", nil, 405, ""},
		{"container gone", "POST", "/api/containers/zz/stop", node.ErrNotFound, 404, "stop zz"},
		{"state conflict", "POST", "/api/containers/w1/unpause", fmt.Errorf("x: %w", node.ErrConflict), 409, "unpause w1"},
		{"docker failure", "POST", "/api/containers/a1/stop", fmt.Errorf("dial unix /var/run/docker.sock"), 502, "stop a1"},
		{"remove", "DELETE", "/api/containers/w1", nil, 204, "remove w1 force=false volumes=false"},
		{"remove with options", "DELETE", "/api/containers/a1?force=true&volumes=1", nil, 204, "remove a1 force=true volumes=true"},
		{"remove running without force", "DELETE", "/api/containers/a1", fmt.Errorf("x: %w", node.ErrConflict), 409, "remove a1 force=false volumes=false"},
		{"remove bad option", "DELETE", "/api/containers/a1?force=yes", nil, 400, ""},
		{"remove invalid id", "DELETE", "/api/containers/a1;rm", nil, 404, ""},
		{"remove missing", "DELETE", "/api/containers/zz", node.ErrNotFound, 404, "remove zz force=false volumes=false"},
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

func TestCrossOriginActionsRefused(t *testing.T) {
	// Another site's page must not be able to stop containers on this
	// loopback server; the dev UI (proxied, same Host) and curl must work.
	tests := []struct {
		name   string
		method string
		header map[string]string
		want   int
	}{
		{"other site POST", "POST", map[string]string{"Origin": "https://evil.example"}, 403},
		{"other port POST", "POST", map[string]string{"Origin": "http://127.0.0.1:9999"}, 403},
		{"same origin POST", "POST", map[string]string{"Origin": "http://127.0.0.1:8080"}, 204},
		{"localhost POST", "POST", map[string]string{"Origin": "http://localhost:5173", "Host": "localhost:5173"}, 204},
		{"rebound domain POST", "POST", map[string]string{"Origin": "http://evil.example:8080", "Host": "evil.example:8080"}, 403},
		{"rebound domain WebSocket", "GET", map[string]string{"Origin": "http://evil.example:8080", "Host": "evil.example:8080", "Upgrade": "websocket"}, 403},
		{"no Origin (curl)", "POST", nil, 204},
		{"other site DELETE", "DELETE", map[string]string{"Origin": "https://evil.example"}, 403},
		{"other site WebSocket", "GET", map[string]string{"Origin": "https://evil.example", "Upgrade": "websocket"}, 403},
		{"other site plain GET", "GET", map[string]string{"Origin": "https://evil.example"}, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := &fakeNode{details: map[string]node.ContainerDetail{"a1": {}}}
			path := "/api/containers/a1"
			if tt.method == "POST" {
				path += "/stop"
			}
			rec := do(newTestServer(t, n), tt.method, path, tt.header)
			if rec.Code != tt.want {
				t.Errorf("code = %d (%s), want %d", rec.Code, rec.Body.String(), tt.want)
			}
			if tt.want == 403 && len(n.calls) != 0 {
				t.Errorf("refused request still reached the node: %v", n.calls)
			}
		})
	}
}
