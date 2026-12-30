package api_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"toyoko/internal/agent/node"
)

var shopNode = &fakeNode{
	containers: []node.Container{
		{ID: "a1", Name: "shop-api-1", Project: "shop", Service: "api", Image: "shop/api:1.8", State: "running"},
		{ID: "w1", Name: "shop-worker-1", Project: "shop", Service: "worker", Image: "shop/worker:1.8", State: "exited"},
		{ID: "b1", Name: "blog-web-1", Project: "blog", Service: "web", Image: "ghost:6", State: "running"},
		{ID: "s1", Name: "scratch", Image: "alpine", State: "running"},
	},
	details: map[string]node.ContainerDetail{
		"w1": {Container: node.Container{ID: "w1", Name: "shop-worker-1", Project: "shop", Service: "worker", State: "exited"}, ExitCode: 1},
	},
}

func getRaw(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, rec.Body.String()
}

func TestListApps(t *testing.T) {
	code, body := getRaw(t, newTestServer(t, shopNode), "/api/apps")
	if code != http.StatusOK {
		t.Fatalf("status = %d, body %s", code, body)
	}
	var apps []struct {
		ID, Health string
	}
	if err := json.Unmarshal([]byte(body), &apps); err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 || apps[0].ID != "blog" || apps[1].ID != "shop" || apps[1].Health != "degraded" {
		t.Errorf("apps = %+v, want blog, then shop degraded by its stopped worker", apps)
	}
}

func TestListAppsEmptyIsArray(t *testing.T) {
	// The UI maps over the list; null would crash it on a fresh host.
	_, body := getRaw(t, newTestServer(t, &fakeNode{}), "/api/apps")
	if strings.TrimSpace(body) != "[]" {
		t.Errorf("body = %s, want []", body)
	}
}

func TestListContainers(t *testing.T) {
	// Unlike /api/apps, the Containers page must include standalone containers.
	code, body := getRaw(t, newTestServer(t, shopNode), "/api/containers")
	if code != http.StatusOK {
		t.Fatalf("status = %d, body %s", code, body)
	}
	var list []struct{ ID, App string }
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range list {
		ids = append(ids, c.ID)
	}
	if strings.Join(ids, ",") != "b1,s1,a1,w1" {
		t.Errorf("ids = %v, want all four containers sorted by name", ids)
	}
	if _, body := getRaw(t, newTestServer(t, &fakeNode{}), "/api/containers"); strings.TrimSpace(body) != "[]" {
		t.Errorf("empty host body = %s, want []", body)
	}
}

func TestGetApp(t *testing.T) {
	h := newTestServer(t, shopNode)
	tests := []struct {
		path string
		want int
	}{
		{"/api/apps/shop", http.StatusOK},
		{"/api/apps/missing", http.StatusNotFound},
		{"/api/apps/..bad", http.StatusNotFound},
	}
	for _, tt := range tests {
		if code, body := getRaw(t, h, tt.path); code != tt.want {
			t.Errorf("GET %s = %d (%s), want %d", tt.path, code, body, tt.want)
		}
	}
	_, body := get(t, h, "/api/apps/shop")
	if body["id"] != "shop" || len(body["services"].([]any)) != 2 {
		t.Errorf("shop = %v, want only shop's two services", body)
	}
}

func TestGetContainer(t *testing.T) {
	h := newTestServer(t, shopNode)
	code, body := get(t, h, "/api/containers/w1")
	if code != http.StatusOK || body["health"] != "degraded" || body["exitCode"] != float64(1) || body["app"] != "shop" {
		t.Errorf("GET w1 = %d %v, want degraded worker with exit 1", code, body)
	}
	if code, _ := get(t, h, "/api/containers/nope"); code != http.StatusNotFound {
		t.Errorf("missing container = %d, want 404", code)
	}
}

func TestGetContainerConfig(t *testing.T) {
	h := newTestServer(t, &fakeNode{
		details: map[string]node.ContainerDetail{"a1": {}},
		configs: map[string]node.ContainerConfig{
			"a1": {Env: []node.EnvVar{{Name: "PASSWORD", Value: "hunter2"}}},
			"b1": {},
		},
	})
	if code, body := getRaw(t, h, "/api/containers/a1/config"); code != http.StatusOK || !strings.Contains(body, "hunter2") {
		t.Errorf("config = %d %s, want the environment", code, body)
	}
	// The Inspect tab shows all of the details, so secrets must not be there.
	if _, body := getRaw(t, h, "/api/containers/a1"); strings.Contains(body, "env") {
		t.Errorf("details = %s, want no environment", body)
	}
	// The UI maps over the lists; null would crash it.
	if _, body := getRaw(t, h, "/api/containers/b1/config"); strings.Contains(body, "null") {
		t.Errorf("empty config = %s, want [] for every list", body)
	}
	for _, id := range []string{"zz", "..bad"} {
		if code, _ := getRaw(t, h, "/api/containers/"+id+"/config"); code != http.StatusNotFound {
			t.Errorf("config of %s = %d, want 404", id, code)
		}
	}
}

func TestDockerFailureHidesDetails(t *testing.T) {
	// Docker errors can contain socket paths; the browser gets a safe message.
	h := newTestServer(t, &fakeNode{err: errors.New("dial unix /var/run/docker.sock: permission denied")})
	for _, path := range []string{"/api/apps", "/api/apps/shop", "/api/containers", "/api/containers/w1", "/api/containers/w1/config"} {
		code, body := get(t, h, path)
		if code != http.StatusBadGateway || body["error"] != "docker request failed" {
			t.Errorf("GET %s = %d %v, want 502 with a safe message", path, code, body)
		}
	}
}
