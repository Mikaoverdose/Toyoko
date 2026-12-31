package node

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/moby/moby/client"
)

// Labels compose puts on containers that say where the project came from.
const (
	workingDirLabel  = "com.docker.compose.project.working_dir"
	configFilesLabel = "com.docker.compose.project.config_files"
	envFileLabel     = "com.docker.compose.project.environment_file"
)

// ComposeProject tells compose which project to work on.
type ComposeProject struct {
	Name string
	// Dir is what relative paths in the compose file are relative to.
	Dir  string
	File string
}

// ComposeOrigin is where a project's containers say they were started from.
// Containers of one project can disagree, so each field lists every value.
type ComposeOrigin struct {
	Dirs     []string
	Files    []string
	EnvFiles []string
}

// Compose runs `docker compose args...` on a project and writes its output to
// out. When ctx ends, compose is interrupted and given time to clean up.
func (d *Docker) Compose(ctx context.Context, p ComposeProject, out io.Writer, args ...string) error {
	return d.compose(ctx, p.Name, p.Dir, []string{"--file", p.File}, out, args...)
}

func (d *Docker) compose(ctx context.Context, name, dir string, files []string, out io.Writer, args ...string) error {
	base := append([]string{"compose", "--ansi", "never", "--progress", "plain",
		"--project-name", name, "--project-directory", dir}, files...)
	cmd := exec.CommandContext(ctx, "docker", append(base, args...)...)
	cmd.Dir = dir
	cmd.Env = composeEnv(d.client.DaemonHost())
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) }
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker compose %s: %w", args[0], err)
	}
	return nil
}

// composeEnv is the environment compose runs with. Compose substitutes
// variables from it into compose files, so the server's own settings are left
// out; only the project's .env counts. DOCKER_HOST pins compose to the same
// daemon as the API client, whatever context the docker CLI has selected.
func composeEnv(host string) []string {
	env := []string{"DOCKER_HOST=" + host}
	for _, key := range []string{"PATH", "HOME", "DOCKER_CONFIG", "DOCKER_CERT_PATH", "DOCKER_TLS_VERIFY", "SSH_AUTH_SOCK"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

// ComposeOrigin reads where a project was started from off its containers. It
// returns ErrNotFound when the project has none.
func (d *Docker) ComposeOrigin(ctx context.Context, project string) (ComposeOrigin, error) {
	res, err := d.client.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", ProjectLabel+"="+project),
	})
	if err != nil {
		return ComposeOrigin{}, fmt.Errorf("list containers: %w", err)
	}
	if len(res.Items) == 0 {
		return ComposeOrigin{}, ErrNotFound
	}
	var o ComposeOrigin
	add := func(values *[]string, value string) {
		if value != "" && !slices.Contains(*values, value) {
			*values = append(*values, value)
		}
	}
	for _, c := range res.Items {
		add(&o.Dirs, c.Labels[workingDirLabel])
		for _, file := range strings.Split(c.Labels[configFilesLabel], ",") {
			add(&o.Files, file)
		}
		for _, file := range strings.Split(c.Labels[envFileLabel], ",") {
			add(&o.EnvFiles, file)
		}
	}
	return o, nil
}
