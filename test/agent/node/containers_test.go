package node_test

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"toyoko/internal/agent/node"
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

func TestContainerConfig(t *testing.T) {
	d := newDocker(t, map[string]http.HandlerFunc{
		"/containers/up/json": writeJSON(`{"Id":"up","Path":"/entry.sh","Args":["redis-server","--save",""],
			"Config":{"Env":["URL=redis://x?a=b","EMPTY=","A=1"]},
			"HostConfig":{"RestartPolicy":{"Name":"on-failure","MaximumRetryCount":3},"Memory":536870912,"NanoCpus":1500000000,
				"PortBindings":{"6379/tcp":[{"HostIp":"","HostPort":""}]}},
			"NetworkSettings":{"Ports":{"6379/tcp":[{"HostIp":"127.0.0.1","HostPort":"32768"}],"53/udp":null}},
			"Mounts":[
				{"Type":"volume","Name":"data","Source":"/var/lib/docker/volumes/data/_data","Destination":"/data","RW":true},
				{"Type":"bind","Source":"/srv/redis.conf","Destination":"/conf","RW":false}]}`),
		"/containers/down/json": writeJSON(`{"Id":"down","Path":"nginx",
			"HostConfig":{"RestartPolicy":{"Name":""},"CpuQuota":50000,"PortBindings":{"80/tcp":[{"HostIp":"","HostPort":"8080"}]}},
			"NetworkSettings":{"Ports":{}}}`),
	})
	tests := map[string]node.ContainerConfig{
		"up": {
			Command: []string{"/entry.sh", "redis-server", "--save", ""},
			Restart: "on-failure:3",
			Memory:  512 << 20,
			CPUs:    1.5,
			// The port Docker picked, not the empty one that was asked for.
			Ports: []node.Port{{Private: 53, Type: "udp"}, {IP: "127.0.0.1", Private: 6379, Public: 32768, Type: "tcp"}},
			Mounts: []node.Mount{
				{Type: "bind", Source: "/srv/redis.conf", Target: "/conf", ReadOnly: true},
				{Type: "volume", Source: "data", Target: "/data"},
			},
			// Only the first = ends the name.
			Env: []node.EnvVar{{Name: "A", Value: "1"}, {Name: "EMPTY"}, {Name: "URL", Value: "redis://x?a=b"}},
		},
		// A stopped container still shows the ports it will get.
		"down": {
			Command: []string{"nginx"},
			Restart: "no",
			CPUs:    0.5,
			Ports:   []node.Port{{Private: 80, Public: 8080, Type: "tcp"}},
		},
	}
	for id, want := range tests {
		got, err := d.ContainerConfig(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", id, got, want)
		}
	}
}
