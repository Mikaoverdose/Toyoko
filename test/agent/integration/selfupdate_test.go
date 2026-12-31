//go:build integration

package integration

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"toyoko/internal/agent/node"
)

// An agent started with `docker run` has its token and mounts only in its
// container. Losing any of them would cut the machine off from Toyoko.
func TestUpdateKeepsSettings(t *testing.T) {
	t.Parallel()
	d := newNode(t)
	const name, network = "toyoko-it-agent", "toyoko-it-agent-net"
	docker(t, "network", "create", network)
	old := docker(t, "run", "-d", "--name", name, "--restart", "unless-stopped", "--network", network,
		"-v", "toyoko-it-agent:/data", "-e", "TOYOKO_TOKEN=secret", "redis:alpine")
	t.Cleanup(func() {
		docker(t, "rm", "-f", name)
		docker(t, "network", "rm", network)
		docker(t, "volume", "rm", "toyoko-it-agent")
	})
	if err := d.Update(t.Context(), old, io.Discard); err != nil {
		t.Fatal(err)
	}
	got := docker(t, "inspect", name, "--format",
		"{{.State.Running}} {{.HostConfig.RestartPolicy.Name}} {{.HostConfig.Binds}} {{.HostConfig.NetworkMode}} {{len .NetworkSettings.Networks}}")
	if want := "true unless-stopped [toyoko-it-agent:/data] " + network + " 1"; got != want {
		t.Errorf("new container = %s\nwant %s", got, want)
	}
	if token := docker(t, "exec", name, "printenv", "TOYOKO_TOKEN"); token != "secret" {
		t.Errorf("token = %q", token)
	}
	if left := docker(t, "ps", "-aq", "--no-trunc", "--filter", "name="+name); left == old || strings.Contains(left, "\n") {
		t.Errorf("containers = %q, want only a new one", left)
	}
}

// Without its agent nobody can reach a machine from Toyoko to repair it.
func TestUpdateGoesBack(t *testing.T) {
	t.Parallel()
	d := newNode(t)
	const name = "toyoko-it-broken"
	// An agent's command always comes from its image. This image's own one
	// ends at once, so the "new version" can't run.
	docker(t, "pull", "-q", "busybox") // or run would print that too
	old := docker(t, "run", "-d", "--name", name, "busybox", "sleep", "600")
	t.Cleanup(func() { docker(t, "rm", "-f", name) })
	if err := d.Update(t.Context(), old, io.Discard); err == nil {
		t.Error("no error for a version that does not run")
	}
	if now := docker(t, "ps", "-q", "--no-trunc", "--filter", "name="+name); now != old {
		t.Errorf("running = %q, want the old container %s", now, old)
	}
}

func TestUpdateWithCompose(t *testing.T) {
	t.Parallel()
	d := newNode(t)
	const name = "toyoko-it-self"
	cleanup(t, name)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "compose.yaml")
	write := func(value string) {
		services := "services:\n  agent:\n    image: redis:alpine\n    environment: [V=" + value + "]\n" +
			"  proxy:\n    image: redis:alpine\n    environment: [V=" + value + "]\n"
		if err := os.WriteFile(file, []byte(services), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	id := func(service string) string {
		return docker(t, "ps", "-q", "--no-trunc", "--filter", "label="+node.ProjectLabel+"="+name, "--filter", "label="+node.ServiceLabel+"="+service)
	}
	write("1")
	docker(t, "compose", "--project-directory", dir, "-p", name, "up", "-d")
	agent, proxy := id("agent"), id("proxy")
	write("2") // stands in for a new image: compose has a reason to replace both
	var out strings.Builder
	if err := d.Update(t.Context(), agent, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if now := id("agent"); now == agent || now == "" {
		t.Errorf("agent = %q, want a new container", now)
	}
	// Someone's own services next to Toyoko are not Toyoko's to restart.
	if now := id("proxy"); now != proxy {
		t.Errorf("proxy was replaced: %s, then %s", proxy, now)
	}
}
