package node_test

import (
	"context"
	"net/http"
	"testing"
)

func TestContainersHealthOnOldDocker(t *testing.T) {
	// Docker before version 29 reports health only inside the status text.
	// Missing it there would show a broken container as fine.
	d := newDocker(t, map[string]http.HandlerFunc{
		"/containers/json": writeJSON(`[
			{"Id":"1","State":"running","Status":"Up 2 hours (unhealthy)"},
			{"Id":"2","State":"running","Status":"Up 2 hours (healthy)"},
			{"Id":"3","State":"running","Status":"Up 1 second (health: starting)"},
			{"Id":"4","State":"running","Status":"Up 2 hours"},
			{"Id":"5","State":"running","Status":"Up 2 hours","Health":{"Status":"unhealthy"}}]`),
	})
	containers, err := d.Containers(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"unhealthy", "healthy", "starting", "", "unhealthy"}
	if len(containers) != len(want) {
		t.Fatalf("got %d containers, want %d", len(containers), len(want))
	}
	for i, c := range containers {
		if c.Health != want[i] {
			t.Errorf("%q: health = %q, want %q", c.Status, c.Health, want[i])
		}
	}
}
