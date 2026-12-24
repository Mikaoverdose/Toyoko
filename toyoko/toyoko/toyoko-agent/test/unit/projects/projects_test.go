package projects_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"toyoko/toyoko/toyoko-agent/internal/node"
	"toyoko/toyoko/toyoko-agent/internal/projects"
	"toyoko/toyoko/toyoko-agent/internal/store"
)

const compose = "services:\n  web:\n    image: redis:${TAG:-alpine}\n"

// fakeNode records compose runs. run, if set, is what compose does.
type fakeNode struct {
	origins map[string]node.ComposeOrigin
	run     func(ctx context.Context, out io.Writer) error

	mu    sync.Mutex
	calls []string
}

func (f *fakeNode) Compose(ctx context.Context, p node.ComposeProject, out io.Writer, args ...string) error {
	f.mu.Lock()
	f.calls = append(f.calls, fmt.Sprintf("%s: %s", p.File, strings.Join(args, " ")))
	f.mu.Unlock()
	if f.run != nil {
		return f.run(ctx, out)
	}
	return nil
}

func (f *fakeNode) ComposeOrigin(_ context.Context, project string) (node.ComposeOrigin, error) {
	if o, ok := f.origins[project]; ok {
		return o, nil
	}
	return node.ComposeOrigin{}, node.ErrNotFound
}

type fixture struct {
	*projects.Manager
	store *store.Store
	node  *fakeNode
	dir   string // where created projects go
}

func setup(t *testing.T, n *fakeNode) fixture {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(t.Context(), filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	f := fixture{store: db, node: n, dir: filepath.Join(dir, "projects")}
	f.Manager, err = projects.New(t.Context(), db, n, f.dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	return f
}

func (f fixture) create(t *testing.T, name string) {
	t.Helper()
	if err := f.Create(t.Context(), name, compose, "TAG=7\n"); err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
}

// finish waits for an operation and returns its result and whole output.
func (f fixture) finish(t *testing.T, id int64) (store.Operation, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var last store.Operation
	var all strings.Builder
	err := f.Watch(ctx, id, func(op store.Operation, output string) error {
		last = op
		all.WriteString(output)
		return nil
	})
	if err != nil || last.Status == store.Running {
		t.Fatalf("operation %d did not finish: %+v, %v", id, last, err)
	}
	return last, all.String()
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestCreateRefusesBadInput(t *testing.T) {
	f := setup(t, &fakeNode{origins: map[string]node.ComposeOrigin{"running": {}}})
	f.create(t, "taken")
	write(t, filepath.Join(f.dir, "leftover", "compose.yaml"), "mine")
	tests := []struct {
		name, project, compose, env string
		kind                        error
	}{
		{"path in name", "../evil", compose, "", projects.ErrInvalid},
		{"empty name", "", compose, "", projects.ErrInvalid},
		{"uppercase name", "Blog", compose, "", projects.ErrInvalid},
		{"not yaml", "a", "services: [", "", projects.ErrInvalid},
		{"unknown key", "a", "services:\n  web:\n    imagee: x\n", "", projects.ErrInvalid},
		{"no services", "a", "services: {}\n", "", projects.ErrInvalid},
		{"required variable missing", "a", "services:\n  web:\n    image: ${IMG:?}\n", "", projects.ErrInvalid},
		{"bad env", "a", compose, "1 =\"x", projects.ErrInvalid},
		{"name taken", "taken", compose, "", projects.ErrConflict},
		// Deploying over someone's running app would replace its containers.
		{"containers exist", "running", compose, "", projects.ErrConflict},
		{"files exist", "leftover", compose, "", projects.ErrConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := f.Create(t.Context(), tt.project, tt.compose, tt.env); !errors.Is(err, tt.kind) {
				t.Errorf("err = %v, want %v", err, tt.kind)
			}
		})
	}
	if list, err := f.List(t.Context()); err != nil || len(list) != 1 {
		t.Errorf("projects = %v (%v), want only the valid one", list, err)
	}
	if data, _ := os.ReadFile(filepath.Join(f.dir, "leftover", "compose.yaml")); string(data) != "mine" {
		t.Errorf("a refused create changed an existing file to %q", data)
	}
}

func TestValidationMessageIsReadable(t *testing.T) {
	f := setup(t, &fakeNode{})
	err := f.Create(t.Context(), "a", "services:\n  web:\n    imagee: x\n", "")
	if want := "compose file is not valid: services.web.imagee is not a known setting"; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestFilesArePrivate(t *testing.T) {
	// .env files hold passwords; other users of the machine must not read them.
	f := setup(t, &fakeNode{})
	f.create(t, "blog")
	for path, want := range map[string]os.FileMode{"": 0o700, "compose.yaml": 0o600, ".env": 0o600} {
		info, err := os.Stat(filepath.Join(f.dir, "blog", path))
		if err != nil || info.Mode().Perm() != want {
			t.Errorf("%q mode = %v (%v), want %v", path, info.Mode().Perm(), err, want)
		}
	}
}

func TestUpdate(t *testing.T) {
	f := setup(t, &fakeNode{})
	f.create(t, "blog")
	files, err := f.Files(t.Context(), "blog")
	if err != nil || files.Compose != compose || files.Env != "TAG=7\n" {
		t.Fatalf("files = %+v, %v", files, err)
	}
	broken := files
	broken.Compose = "services: ["
	if err := f.Update(t.Context(), "blog", broken); !errors.Is(err, projects.ErrInvalid) {
		t.Errorf("saving a broken file = %v, want ErrInvalid", err)
	}

	// Someone edits the file over SSH while it is open in the browser.
	path := filepath.Join(f.dir, "blog", "compose.yaml")
	write(t, path, compose+"# by hand\n")
	files.Env = "TAG=8\n"
	if err := f.Update(t.Context(), "blog", files); !errors.Is(err, projects.ErrConflict) {
		t.Errorf("overwriting a newer file = %v, want ErrConflict", err)
	}
	if data, _ := os.ReadFile(path); string(data) != compose+"# by hand\n" {
		t.Errorf("the hand edit was lost: %q", data)
	}
	files, _ = f.Files(t.Context(), "blog")
	files.Env = "TAG=8\n"
	if err := f.Update(t.Context(), "blog", files); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Files(t.Context(), "blog"); got.Env != "TAG=8\n" {
		t.Errorf("env = %q after saving", got.Env)
	}
}

func TestOneOperationAtATime(t *testing.T) {
	// Two compose commands on one project race each other, and editing the
	// file under a running one deploys something nobody asked for.
	release := make(chan struct{})
	f := setup(t, &fakeNode{run: func(_ context.Context, out io.Writer) error {
		fmt.Fprint(out, "working\n")
		<-release
		return nil
	}})
	f.create(t, "blog")
	f.create(t, "shop")
	op, err := f.Start(t.Context(), "blog", "up")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Start(t.Context(), "blog", "restart"); !errors.Is(err, projects.ErrConflict) {
		t.Errorf("second operation = %v, want ErrConflict", err)
	}
	if _, err := f.Delete(t.Context(), "blog", false); !errors.Is(err, projects.ErrConflict) {
		t.Errorf("delete while running = %v, want ErrConflict", err)
	}
	files, _ := f.Files(t.Context(), "blog")
	if err := f.Update(t.Context(), "blog", files); !errors.Is(err, projects.ErrConflict) {
		t.Errorf("save while running = %v, want ErrConflict", err)
	}
	if got := f.Running()["blog"]; got.ID != op.ID {
		t.Errorf("running = %+v, want operation %d", got, op.ID)
	}
	other, err := f.Start(t.Context(), "shop", "up")
	if err != nil {
		t.Errorf("another project is blocked too: %v", err)
	}
	close(release)
	f.finish(t, op.ID)
	f.finish(t, other.ID)
	if _, err := f.Start(t.Context(), "blog", "restart"); err != nil {
		t.Errorf("start after the first finished: %v", err)
	}
}

func TestFailedOperationKeepsOutput(t *testing.T) {
	f := setup(t, &fakeNode{run: func(_ context.Context, out io.Writer) error {
		fmt.Fprint(out, "manifest unknown")
		return errors.New("exit status 18")
	}})
	f.create(t, "blog")
	op, err := f.Start(t.Context(), "blog", "up")
	if err != nil {
		t.Fatal(err)
	}
	f.finish(t, op.ID)
	// Read it again the way a browser opened later does, from the store.
	got, output := f.finish(t, op.ID)
	if got.Status != store.Failed || got.FinishedAt.IsZero() || !strings.Contains(output, "manifest unknown") || !strings.Contains(output, "exit status 18") {
		t.Errorf("operation = %+v, output %q; want failed with compose's output and the reason", got, output)
	}
}

func TestLateWatcherGetsEverything(t *testing.T) {
	step := make(chan struct{})
	f := setup(t, &fakeNode{run: func(_ context.Context, out io.Writer) error {
		fmt.Fprint(out, "one\ntw")
		step <- struct{}{}
		<-step
		fmt.Fprint(out, "o\nthree")
		return nil
	}})
	f.create(t, "blog")
	op, err := f.Start(t.Context(), "blog", "up")
	if err != nil {
		t.Fatal(err)
	}
	<-step
	var parts []string
	err = f.Watch(t.Context(), op.ID, func(_ store.Operation, output string) error {
		if len(parts) == 0 {
			step <- struct{}{}
		}
		parts = append(parts, output)
		return nil
	})
	if got := strings.Join(parts, ""); err != nil || parts[0] != "one\n" || got != "one\ntwo\nthree" {
		t.Errorf("parts = %q (%v), want whole lines first and nothing lost or repeated", parts, err)
	}
}

func TestLongOutputKeepsTheEnd(t *testing.T) {
	f := setup(t, &fakeNode{run: func(_ context.Context, out io.Writer) error {
		for i := range 40_000 {
			fmt.Fprintf(out, "%06d %s\n", i, strings.Repeat("x", 80))
		}
		return errors.New("the end")
	}})
	f.create(t, "blog")
	op, err := f.Start(t.Context(), "blog", "up")
	if err != nil {
		t.Fatal(err)
	}
	f.finish(t, op.ID)
	_, output := f.finish(t, op.ID)
	if len(output) > 1<<20+100 || !strings.Contains(output, "039999 ") || !strings.HasSuffix(output, "the end\n") {
		t.Errorf("kept %d bytes ending in %q, want at most 1 MiB and the end", len(output), output[max(0, len(output)-40):])
	}
	if first, _, _ := strings.Cut(output, "\n"); len(first) != 87 {
		t.Errorf("first line = %q, want a whole line", first)
	}
}

func TestCloseInterruptsAndRecords(t *testing.T) {
	// Shutting down must not leave an operation that looks like it still runs.
	started := make(chan struct{})
	f := setup(t, &fakeNode{run: func(ctx context.Context, _ io.Writer) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}})
	f.create(t, "blog")
	op, err := f.Start(t.Context(), "blog", "up")
	if err != nil {
		t.Fatal(err)
	}
	<-started
	f.Close()
	got, output, err := f.store.Operation(t.Context(), op.ID)
	if err != nil || got.Status != store.Failed || !strings.Contains(output, "shut down") {
		t.Errorf("operation = %+v %q %v, want failed because of the shutdown", got, output, err)
	}
	if _, err := f.Start(t.Context(), "blog", "up"); !errors.Is(err, projects.ErrConflict) {
		t.Errorf("start after close = %v, want ErrConflict", err)
	}
}

func TestDeleteKeepsData(t *testing.T) {
	f := setup(t, &fakeNode{})
	f.create(t, "blog")
	f.create(t, "shop")
	data := filepath.Join(f.dir, "blog", "data", "db.sqlite")
	write(t, data, "precious")
	for name, volumes := range map[string]bool{"blog": false, "shop": true} {
		op, err := f.Delete(t.Context(), name, volumes)
		if err != nil {
			t.Fatal(err)
		}
		if got, output := f.finish(t, op.ID); got.Status != store.Succeeded {
			t.Fatalf("delete %s failed: %s", name, output)
		}
	}
	if !exists(data) || exists(filepath.Join(f.dir, "blog", ".env")) {
		t.Error("deleting must keep the app's data and remove Toyoko's own files")
	}
	if exists(filepath.Join(f.dir, "shop")) {
		t.Error("an empty project folder was left behind")
	}
	// Volumes are the user's data; they may only go when asked for.
	for _, call := range f.node.calls {
		if strings.Contains(call, "--volumes") != strings.Contains(call, "shop") {
			t.Errorf("wrong volume handling: %s", call)
		}
	}
	if list, _ := f.List(t.Context()); len(list) != 0 {
		t.Errorf("projects = %v, want none", list)
	}
	f.create(t, "blog") // the name is free again
}

func TestFailedDeleteKeepsProject(t *testing.T) {
	f := setup(t, &fakeNode{run: func(context.Context, io.Writer) error { return errors.New("docker is down") }})
	f.create(t, "blog")
	op, err := f.Delete(t.Context(), "blog", false)
	if err != nil {
		t.Fatal(err)
	}
	f.finish(t, op.ID)
	if _, err := f.Files(t.Context(), "blog"); err != nil {
		t.Errorf("files after a failed delete: %v; its containers may still run, so it must stay manageable", err)
	}
}

func TestAdopt(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "app", "docker-compose.yml")
	dir := filepath.Dir(file)
	write(t, file, compose)
	write(t, filepath.Join(home, "broken", "compose.yaml"), "services: [")
	one := func(dir string, files ...string) node.ComposeOrigin {
		return node.ComposeOrigin{Dirs: []string{dir}, Files: files}
	}
	withEnv := one(dir, file)
	withEnv.EnvFiles = []string{"/tmp/other.env"}
	f := setup(t, &fakeNode{origins: map[string]node.ComposeOrigin{
		"app":      one(dir, file),
		"override": one(dir, file, "/tmp/override.yaml"),
		"two-dirs": {Dirs: []string{dir, "/srv"}, Files: []string{file}},
		"no-label": {},
		"gone":     one("/nowhere", "/nowhere/compose.yaml"),
		"broken":   one(filepath.Join(home, "broken"), filepath.Join(home, "broken", "compose.yaml")),
		"env-file": withEnv,
	}})
	// Adopting with a file missing would drop its settings on the next deploy.
	for name, kind := range map[string]error{
		"override": projects.ErrConflict, "two-dirs": projects.ErrConflict, "no-label": projects.ErrConflict,
		"gone": projects.ErrConflict, "env-file": projects.ErrConflict, "broken": projects.ErrInvalid, "missing": projects.ErrNotFound,
	} {
		if err := f.Adopt(t.Context(), name); !errors.Is(err, kind) {
			t.Errorf("adopt %s = %v, want %v", name, err, kind)
		}
	}
	if _, err := f.Start(t.Context(), "app", "down"); !errors.Is(err, projects.ErrNotFound) {
		t.Errorf("action before adopting = %v, want it refused", err)
	}

	if err := f.Adopt(t.Context(), "app"); err != nil {
		t.Fatal(err)
	}
	op, err := f.Start(t.Context(), "app", "up")
	if err != nil {
		t.Fatal(err)
	}
	f.finish(t, op.ID)
	if want := file + ": up --detach --remove-orphans"; f.node.calls[0] != want {
		t.Errorf("compose ran %q, want %q in the app's own folder", f.node.calls[0], want)
	}
	op, err = f.Delete(t.Context(), "app", false)
	if err != nil {
		t.Fatal(err)
	}
	f.finish(t, op.ID)
	if !exists(file) {
		t.Error("deleting an adopted app removed the user's own compose file")
	}
}

func TestUpdatePullsBeforeDeploying(t *testing.T) {
	n := &fakeNode{}
	f := setup(t, n)
	f.create(t, "blog")
	op, err := f.Start(t.Context(), "blog", "update")
	if err != nil {
		t.Fatal(err)
	}
	if op, output := f.finish(t, op.ID); op.Status != store.Succeeded {
		t.Fatalf("update = %s: %s", op.Status, output)
	}
	if len(n.calls) != 2 || !strings.Contains(n.calls[0], "pull") || !strings.Contains(n.calls[1], "up --detach") {
		t.Errorf("calls = %q, want pull, then up", n.calls)
	}

	// When the pull fails there is nothing new to deploy, and recreating
	// containers would only cause downtime.
	n.calls = nil
	n.run = func(context.Context, io.Writer) error { return errors.New("no route to registry") }
	op, err = f.Start(t.Context(), "blog", "update")
	if err != nil {
		t.Fatal(err)
	}
	if op, _ := f.finish(t, op.ID); op.Status != store.Failed || len(n.calls) != 1 {
		t.Errorf("failed update = %s after %q, want failed after the pull", op.Status, n.calls)
	}
}
