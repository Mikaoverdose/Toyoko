package apps_test

import (
	"testing"

	"toyoko/internal/apps"
	"toyoko/internal/node"
)

func TestContainerHealth(t *testing.T) {
	tests := []struct {
		state, health string
		want          apps.Health
		why           string
	}{
		{"running", "", apps.Healthy, "no healthcheck: running is all we know"},
		{"running", "none", apps.Healthy, "explicitly no healthcheck"},
		{"running", "healthy", apps.Healthy, "passing healthcheck"},
		{"running", "starting", apps.Progressing, "healthcheck has not passed yet"},
		{"running", "unhealthy", apps.Degraded, "running but failing its healthcheck"},
		{"created", "", apps.Progressing, "about to start"},
		{"restarting", "", apps.Degraded, "crash loop"},
		{"exited", "", apps.Degraded, "a stopped service is down, even after exit 0"},
		{"dead", "", apps.Degraded, "daemon could not stop it cleanly"},
		{"paused", "", apps.Degraded, "not serving traffic"},
		{"removing", "", apps.Degraded, "going away"},
		{"weird", "", apps.Unknown, "states Docker may add later"},
	}
	for _, tt := range tests {
		if got := apps.ContainerHealth(tt.state, tt.health); got != tt.want {
			t.Errorf("ContainerHealth(%q, %q) = %s, want %s (%s)", tt.state, tt.health, got, tt.want, tt.why)
		}
	}
}

func TestGroup(t *testing.T) {
	containers := []node.Container{
		{ID: "3", Name: "shop-api-2", Project: "shop", Service: "api", Image: "shop/api:1.8", State: "running"},
		{ID: "1", Name: "shop-api-1", Project: "shop", Service: "api", Image: "shop/api:1.8", State: "running", Status: "Up 2 hours"},
		{ID: "2", Name: "shop-worker-1", Project: "shop", Service: "worker", Image: "shop/worker:1.8", State: "exited"},
		{ID: "4", Name: "blog-web-1", Project: "blog", Service: "web", Image: "ghost:6", State: "running", Health: "starting"},
		{ID: "5", Name: "stray", State: "running"}, // no compose label: not an app
	}

	got := apps.Group(containers)

	if len(got) != 2 || got[0].ID != "blog" || got[1].ID != "shop" {
		t.Fatalf("apps = %+v, want blog then shop", got)
	}
	blog, shop := got[0], got[1]

	if blog.Health != apps.Progressing {
		t.Errorf("blog health = %s, want progressing (its only container is starting)", blog.Health)
	}
	if shop.Health != apps.Degraded {
		t.Errorf("shop health = %s, want degraded (one stopped worker must flag the app)", shop.Health)
	}
	if shop.Method != "manual" || shop.Revision != "" || shop.Target != "" {
		t.Errorf("shop git fields = %+v, want empty until a Git source exists", shop)
	}

	if len(shop.Services) != 2 || shop.Services[0].Name != "api" || shop.Services[1].Name != "worker" {
		t.Fatalf("shop services = %+v, want api then worker", shop.Services)
	}
	api := shop.Services[0]
	if api.Image != "shop/api:1.8" {
		t.Errorf("api image = %q", api.Image)
	}
	wantAPI := []apps.Container{
		{ID: "1", Name: "shop-api-1", Health: apps.Healthy, Status: "Up 2 hours"},
		{ID: "3", Name: "shop-api-2", Health: apps.Healthy},
	}
	if len(api.Containers) != len(wantAPI) {
		t.Fatalf("api containers = %+v, want %+v", api.Containers, wantAPI)
	}
	for i, c := range wantAPI {
		if api.Containers[i] != c {
			t.Errorf("api container %d = %+v, want %+v", i, api.Containers[i], c)
		}
	}
}

func TestGroupEmpty(t *testing.T) {
	// The UI calls .map on the result, so it must encode as [] not null.
	if got := apps.Group(nil); got == nil || len(got) != 0 {
		t.Errorf("Group(nil) = %#v, want empty non-nil slice", got)
	}
}

func TestDetailNetworksNeverNull(t *testing.T) {
	if got := apps.Detail(node.ContainerDetail{}); got.Networks == nil {
		t.Error("Detail networks = nil, want [] so the UI can render it")
	}
}
