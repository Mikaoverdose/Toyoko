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

func TestCompletedNeedsRestartPolicy(t *testing.T) {
	// Many servers exit with 0 when they are stopped. One that Docker should
	// keep running is down, not done; a job without a restart policy is done.
	d := newDocker(t, map[string]http.HandlerFunc{
		"/containers/json": writeJSON(`[
			{"Id":"job","State":"exited","Status":"Exited (0) 2 days ago"},
			{"Id":"retry","State":"exited","Status":"Exited (0) 2 days ago"},
			{"Id":"server","State":"exited","Status":"Exited (0) 2 days ago"},
			{"Id":"failed","State":"exited","Status":"Exited (1) 2 days ago"},
			{"Id":"gone","State":"exited","Status":"Exited (0) 2 days ago"},
			{"Id":"up","State":"running","Status":"Up 2 days"}]`),
		"/containers/job/json":    writeJSON(`{"Id":"job","State":{"Status":"exited"},"HostConfig":{"RestartPolicy":{"Name":"no"}}}`),
		"/containers/retry/json":  writeJSON(`{"Id":"retry","State":{"Status":"exited"},"HostConfig":{"RestartPolicy":{"Name":"on-failure"}}}`),
		"/containers/server/json": writeJSON(`{"Id":"server","State":{"Status":"exited"},"HostConfig":{"RestartPolicy":{"Name":"unless-stopped"}}}`),
		"/containers/failed/json": writeJSON(`{"Id":"failed","State":{"Status":"exited","ExitCode":1},"HostConfig":{"RestartPolicy":{"Name":"no"}}}`),
		"/containers/gone/json":   http.NotFound,
	})
	containers, err := d.Containers(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"job": true, "retry": true}
	if len(containers) != 6 {
		t.Fatalf("got %d containers, want 6", len(containers))
	}
	for _, c := range containers {
		if c.Completed != want[c.ID] {
			t.Errorf("%s: completed = %t, want %t", c.ID, c.Completed, want[c.ID])
		}
	}
	// The details panel must agree with the list.
	if c, err := d.Container(context.Background(), "failed"); err != nil || c.Completed {
		t.Errorf("failed job = %+v, %v; want it not completed", c, err)
	}
}
