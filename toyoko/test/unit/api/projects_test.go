package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const composeYAML = "services:\n  web:\n    image: redis:alpine\n"

func sendJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(string(data)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: decode %q: %v", method, path, rec.Body, err)
		}
	}
	return rec.Code, out
}

func TestProjectLifecycle(t *testing.T) {
	ctx := testContext(t)
	h := newTestServer(t, &fakeNode{})
	if code, body := sendJSON(t, h, "POST", "/api/apps", map[string]string{"name": "blog", "compose": composeYAML, "env": "TOKEN=x\n"}); code != 201 || body["id"] != "blog" {
		t.Fatalf("create = %d %v", code, body)
	}

	// A new app has no containers yet, but must be listed to be started.
	code, app := get(t, h, "/api/apps/blog")
	if services, ok := app["services"].([]any); code != 200 || app["managed"] != true || app["health"] != "unknown" || !ok || len(services) != 0 {
		t.Errorf("app = %d %v, want managed, unknown health and an empty services array", code, app)
	}

	rec := do(h, "GET", "/api/apps/blog/compose", nil)
	var files map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &files); err != nil || files["compose"] != composeYAML || files["env"] != "TOKEN=x\n" {
		t.Fatalf("compose = %d %s", rec.Code, rec.Body)
	}
	files["env"] = "TOKEN=y\n"
	if code, body := sendJSON(t, h, "PUT", "/api/apps/blog/compose", files); code != 204 {
		t.Errorf("save = %d %v", code, body)
	}
	if code, _ := sendJSON(t, h, "PUT", "/api/apps/blog/compose", files); code != 409 {
		t.Errorf("saving an outdated version = %d, want 409", code)
	}

	code, op := sendJSON(t, h, "POST", "/api/apps/blog/up", nil)
	if code != 202 || op["app"] != "blog" || op["action"] != "up" || op["status"] != "running" {
		t.Fatalf("up = %d %v", code, op)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/operations/1/output", nil)
	if err != nil {
		t.Fatal(err)
	}
	var output, status string
	for {
		var message struct {
			Operation struct{ Status string }
			Output    string
		}
		err := wsjson.Read(ctx, conn, &message)
		if websocket.CloseStatus(err) == websocket.StatusNormalClosure {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		output += message.Output
		status = message.Operation.Status
	}
	if output != "compose blog up --detach --remove-orphans\n" || status != "succeeded" {
		t.Errorf("output = %q, status %q", output, status)
	}
}

func TestProjectErrors(t *testing.T) {
	h := newTestServer(t, shopNode)
	tests := []struct {
		name, method, path string
		body               any
		want               int
	}{
		{"invalid compose", "POST", "/api/apps", map[string]string{"name": "x", "compose": "nope"}, 400},
		{"invalid name", "POST", "/api/apps", map[string]string{"name": "../x", "compose": composeYAML}, 400},
		{"not an object", "POST", "/api/apps", "text", 400},
		{"too large", "POST", "/api/apps", map[string]string{"name": "x", "compose": strings.Repeat("#", 1<<20)}, 413},
		// shop runs, but Toyoko does not manage it, so it stays read-only.
		{"up unmanaged", "POST", "/api/apps/shop/up", nil, 404},
		{"delete unmanaged", "DELETE", "/api/apps/shop", nil, 404},
		{"unknown action", "POST", "/api/apps/shop/exec", nil, 404},
		{"delete bad option", "DELETE", "/api/apps/shop?volumes=maybe", nil, 400},
		{"invalid id", "PUT", "/api/apps/..x/compose", nil, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := sendJSON(t, h, tt.method, tt.path, tt.body)
			if code != tt.want || body["error"] == "" {
				t.Errorf("%s %s = %d %v, want %d with a message", tt.method, tt.path, code, body, tt.want)
			}
		})
	}
}

func TestComposeRefusesReboundDomain(t *testing.T) {
	// .env files hold passwords. A site can point its own domain at 127.0.0.1
	// and read GET answers from its page, with no Origin header to check.
	h := newTestServer(t, &fakeNode{})
	if code, _ := sendJSON(t, h, "POST", "/api/apps", map[string]string{"name": "blog", "compose": composeYAML, "env": "TOKEN=secret"}); code != 201 {
		t.Fatal("create failed")
	}
	for host, want := range map[string]int{"evil.example:8080": 403, "localhost:5173": 200, "127.0.0.1:8080": 200, "[::1]:8080": 200} {
		rec := do(h, "GET", "/api/apps/blog/compose", map[string]string{"Host": host})
		if rec.Code != want || (want == 403 && strings.Contains(rec.Body.String(), "secret")) {
			t.Errorf("host %s = %d %s, want %d", host, rec.Code, rec.Body, want)
		}
	}
}
