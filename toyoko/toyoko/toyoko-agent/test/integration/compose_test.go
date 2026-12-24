//go:build integration

package integration

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"toyoko/toyoko/toyoko-agent/internal/node"
	"toyoko/toyoko/toyoko-agent/internal/projects"
	"toyoko/toyoko/toyoko-agent/internal/store"
)

const (
	stackV1 = "services:\n  web:\n    image: redis:alpine\n    environment:\n      GREETING: ${GREETING}\n"
	// never becomes healthy, so `up` waits until it is interrupted.
	stackStuck = "services:\n  db:\n    image: redis:alpine\n    healthcheck:\n      test: 'false'\n      start_period: 10m\n  web:\n    image: redis:alpine\n    depends_on:\n      db:\n        condition: service_healthy\n"
)

func newManager(t *testing.T, dir string) (*projects.Manager, func()) {
	t.Helper()
	d, err := node.NewDocker()
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(t.Context(), filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := projects.New(t.Context(), db, d, filepath.Join(dir, "projects"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return m, func() {
		m.Close()
		_ = db.Close()
		_ = d.Close()
	}
}

// cleanup removes whatever a test project left behind, even if it failed.
func cleanup(t *testing.T, project string) {
	t.Cleanup(func() {
		if out, err := exec.Command("docker", "compose", "-p", project, "down", "--volumes", "--timeout", "1").CombinedOutput(); err != nil {
			t.Errorf("clean up %s: %v\n%s", project, err, out)
		}
	})
}

func finish(t *testing.T, m *projects.Manager, op store.Operation, err error) (store.Operation, string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	var output strings.Builder
	if err := m.Watch(ctx, op.ID, func(o store.Operation, s string) error {
		op = o
		output.WriteString(s)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return op, output.String()
}

func TestProjectAgainstDocker(t *testing.T) {
	t.Parallel()
	const name = "toyoko-it-project"
	cleanup(t, name)
	dir := t.TempDir()
	m, stop := newManager(t, dir)
	if err := m.Create(t.Context(), name, stackV1, "GREETING=hello\n"); err != nil {
		t.Fatal(err)
	}
	op, err := m.Start(t.Context(), name, "up")
	if op, output := finish(t, m, op, err); op.Status != store.Succeeded || !strings.Contains(output, "Started") {
		t.Fatalf("up = %s:\n%s", op.Status, output)
	}
	container := name + "-web-1"
	if env := docker(t, "exec", container, "printenv", "GREETING"); env != "hello" {
		t.Errorf("GREETING = %q, want the value from .env", env)
	}

	// The project must still be there after a server restart.
	stop()
	m, stop = newManager(t, dir)
	defer stop()
	files, err := m.Files(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	files.Env = "GREETING=bye\n"
	if err := m.Update(t.Context(), name, files); err != nil {
		t.Fatal(err)
	}
	op, err = m.Start(t.Context(), name, "up")
	finish(t, m, op, err)
	if env := docker(t, "exec", container, "printenv", "GREETING"); env != "bye" {
		t.Errorf("GREETING = %q after editing and deploying, want bye", env)
	}

	files, _ = m.Files(t.Context(), name)
	files.Compose = stackV1 + "    entrypoint: /no-such-command\n"
	if err := m.Update(t.Context(), name, files); err != nil {
		t.Fatal(err)
	}
	op, err = m.Start(t.Context(), name, "up")
	if op, output := finish(t, m, op, err); op.Status != store.Failed || !strings.Contains(output, "/no-such-command") {
		t.Errorf("up with a broken entrypoint = %s:\n%s\nwant failed with Docker's reason", op.Status, output)
	}

	op, err = m.Delete(t.Context(), name, true)
	if op, output := finish(t, m, op, err); op.Status != store.Succeeded {
		t.Errorf("delete = %s:\n%s", op.Status, output)
	}
	if left := docker(t, "ps", "-aq", "--filter", "label="+node.ProjectLabel+"="+name); left != "" {
		t.Errorf("containers left after delete: %s", left)
	}
}

func TestAdoptAgainstDocker(t *testing.T) {
	t.Parallel()
	// Adopting relies on labels only compose itself writes.
	const name = "toyoko-it-adopt"
	cleanup(t, name)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "docker-compose.yml")
	if err := os.WriteFile(file, []byte(stackV1), 0o600); err != nil {
		t.Fatal(err)
	}
	docker(t, "compose", "--project-directory", dir, "-p", name, "up", "-d")
	id := docker(t, "ps", "-q", "--no-trunc", "--filter", "label="+node.ProjectLabel+"="+name)

	m, stop := newManager(t, t.TempDir())
	defer stop()
	if err := m.Adopt(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	op, err := m.Start(t.Context(), name, "up")
	if op, output := finish(t, m, op, err); op.Status != store.Succeeded {
		t.Fatalf("redeploy = %s:\n%s", op.Status, output)
	}
	// Nothing changed, so taking over must not restart the user's containers.
	if now := docker(t, "ps", "-q", "--no-trunc", "--filter", "label="+node.ProjectLabel+"="+name); now != id {
		t.Errorf("container was replaced: %s, then %s", id, now)
	}
}

func TestShutdownInterruptsCompose(t *testing.T) {
	t.Parallel()
	const name = "toyoko-it-stuck"
	cleanup(t, name)
	m, stop := newManager(t, t.TempDir())
	if err := m.Create(t.Context(), name, stackStuck, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(t.Context(), name, "up"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for docker(t, "ps", "-q", "--filter", "label="+node.ProjectLabel+"="+name) == "" {
		if time.Now().After(deadline) {
			t.Fatal("db never started")
		}
		time.Sleep(200 * time.Millisecond)
	}
	start := time.Now()
	stop()
	// Past ten seconds compose had to be killed instead of stopping itself.
	if took := time.Since(start); took > 8*time.Second {
		t.Errorf("shutdown took %s", took)
	}
	// The docker CLI runs compose as a child, which must not outlive it.
	if out, _ := exec.Command("pgrep", "-f", "project-name "+name).Output(); len(out) > 0 {
		t.Errorf("compose still runs: %s", out)
	}
}
