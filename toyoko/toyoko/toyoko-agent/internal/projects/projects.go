// Package projects manages compose projects: their files on disk, and the
// compose commands run on them. Commands belong to the server, not to the
// browser that started them, so closing a tab never stops a deploy halfway.
package projects

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"toyoko/toyoko/toyoko-agent/internal/node"
	"toyoko/toyoko/toyoko-agent/internal/store"
)

// Kinds of Error.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid")
)

// Error is a problem the user can act on. Its message is safe to show.
type Error struct {
	Kind    error
	Message string
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Kind }

// Node is the part of a node that projects need.
type Node interface {
	Compose(ctx context.Context, p node.ComposeProject, out io.Writer, args ...string) error
	ComposeOrigin(ctx context.Context, project string) (node.ComposeOrigin, error)
}

// operationTimeout stops a hung command from blocking its project forever.
// It is long because slow connections pull large images.
const operationTimeout = time.Hour

// validName is what compose accepts as a project name. It is also a safe
// folder name.
var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// Compose commands. Services deleted from the file are removed too, or they
// would keep running unseen.
var (
	up   = []string{"up", "--detach", "--remove-orphans"}
	down = []string{"down", "--remove-orphans"}
	pull = []string{"pull", "--ignore-buildable"}
)

// actions maps what the API offers to the compose commands it runs in turn.
var actions = map[string][][]string{
	"up":      {up},
	"down":    {down},
	"restart": {{"restart"}},
	"pull":    {pull},
	"update":  {pull, up},
}

// Manager is safe for concurrent use. Close it on shutdown.
type Manager struct {
	store *store.Store
	node  Node
	dir   string
	log   *slog.Logger

	ctx    context.Context // ends on Close; operations outlive requests
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// mu guards running, and keeps files from changing while an operation
	// that uses them starts.
	mu      sync.Mutex
	running map[string]*liveOperation
}

// New returns a manager that keeps the projects it creates under dir.
func New(ctx context.Context, s *store.Store, n Node, dir string, log *slog.Logger) (*Manager, error) {
	if err := s.FailInterrupted(ctx); err != nil {
		return nil, err
	}
	m := &Manager{store: s, node: n, dir: dir, log: log, running: map[string]*liveOperation{}}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	return m, nil
}

// Close interrupts running operations and waits until they are recorded.
func (m *Manager) Close() {
	m.mu.Lock()
	m.cancel()
	m.mu.Unlock()
	m.wg.Wait()
}

// List returns every managed project.
func (m *Manager) List(ctx context.Context) ([]store.Project, error) {
	return m.store.Projects(ctx)
}

// Create saves a new project without starting it.
func (m *Manager) Create(ctx context.Context, name, compose, env string) error {
	if !validName.MatchString(name) {
		return &Error{ErrInvalid, "name must start with a letter or number and use only lowercase letters, numbers, - and _"}
	}
	_, err := m.node.ComposeOrigin(ctx, name)
	if err == nil {
		return &Error{ErrConflict, fmt.Sprintf("containers of an app named %s already exist", name)}
	}
	if !errors.Is(err, node.ErrNotFound) {
		return err
	}
	p := store.Project{Name: name, Dir: filepath.Join(m.dir, name)}
	p.File = filepath.Join(p.Dir, composeFile)
	if err := validate(ctx, name, p.Dir, p.File, compose, env); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.store.AddProject(ctx, p); errors.Is(err, store.ErrExists) {
		return &Error{ErrConflict, fmt.Sprintf("an app named %s already exists", name)}
	} else if err != nil {
		return err
	}
	if err := createFiles(p, compose, env); err != nil {
		return errors.Join(err, m.store.RemoveProject(context.WithoutCancel(ctx), name))
	}
	return nil
}

func createFiles(p store.Project, compose, env string) error {
	// The folder can hold data left by a deleted app, but its compose files
	// are gone; if they aren't, someone else put them there.
	for _, path := range []string{p.File, filepath.Join(p.Dir, envFile)} {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			return errors.Join(&Error{ErrConflict, path + " already exists"}, err)
		}
	}
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return err
	}
	if err := writeFiles(p.Dir, p.File, compose, env); err != nil {
		return errors.Join(err, removeFiles(p))
	}
	return nil
}

// Adopt makes a project that was started outside Toyoko manageable. It stays
// in its own folder: moving the file would break its relative paths, and an
// app whose ./data suddenly points elsewhere comes up empty.
func (m *Manager) Adopt(ctx context.Context, name string) error {
	origin, err := m.node.ComposeOrigin(ctx, name)
	if errors.Is(err, node.ErrNotFound) {
		return &Error{ErrNotFound, "app not found"}
	}
	if err != nil {
		return err
	}
	if len(origin.Dirs) != 1 || len(origin.Files) == 0 {
		return &Error{ErrConflict, "its containers don't say which folder they were started from"}
	}
	if len(origin.Files) > 1 {
		return &Error{ErrConflict, "it was started from several compose files, which Toyoko can't manage yet: " + strings.Join(origin.Files, ", ")}
	}
	p := store.Project{Name: name, Dir: origin.Dirs[0], File: origin.Files[0], Adopted: true}
	for _, file := range origin.EnvFiles {
		if file != filepath.Join(p.Dir, envFile) {
			return &Error{ErrConflict, "it was started with its own --env-file, which Toyoko can't manage yet: " + file}
		}
	}
	if !filepath.IsAbs(p.Dir) || !filepath.IsAbs(p.File) {
		return &Error{ErrConflict, "its compose file is not a file on this machine: " + p.File}
	}
	files, err := readFiles(p.Dir, p.File)
	if err != nil {
		return errors.Join(&Error{ErrConflict, "its compose file can't be read: " + p.File}, err)
	}
	if err := validate(ctx, name, p.Dir, p.File, files.Compose, files.Env); err != nil {
		return err
	}
	if err := m.store.AddProject(ctx, p); errors.Is(err, store.ErrExists) {
		return &Error{ErrConflict, "Toyoko already manages this app"}
	} else if err != nil {
		return err
	}
	return nil
}

func (m *Manager) project(ctx context.Context, name string) (store.Project, error) {
	p, err := m.store.Project(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		return p, &Error{ErrNotFound, "Toyoko does not manage this app"}
	}
	return p, err
}

// Files returns a project's compose file and .env.
func (m *Manager) Files(ctx context.Context, name string) (Files, error) {
	p, err := m.project(ctx, name)
	if err != nil {
		return Files{}, err
	}
	files, err := readFiles(p.Dir, p.File)
	if errors.Is(err, fs.ErrNotExist) {
		return Files{}, &Error{ErrConflict, "the compose file is missing: " + p.File}
	}
	return files, err
}

// Update saves edited files without deploying them. files.Version must be the
// version that was edited, so changes made on disk are not overwritten.
func (m *Manager) Update(ctx context.Context, name string, files Files) error {
	p, err := m.project(ctx, name)
	if err != nil {
		return err
	}
	if err := validate(ctx, name, p.Dir, p.File, files.Compose, files.Env); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running[name] != nil {
		return busy(m.running[name])
	}
	current, err := m.Files(ctx, name)
	if err != nil {
		return err
	}
	if current.Version != files.Version {
		return &Error{ErrConflict, "the files changed on disk since you opened them; cancel and open the editor again to see the new version"}
	}
	return writeFiles(p.Dir, p.File, files.Compose, files.Env)
}

// Start runs up, down, restart, pull or update on a project in the background.
func (m *Manager) Start(ctx context.Context, name, action string) (store.Operation, error) {
	commands, ok := actions[action]
	if !ok {
		return store.Operation{}, &Error{ErrNotFound, "unknown action"}
	}
	p, err := m.project(ctx, name)
	if err != nil {
		return store.Operation{}, err
	}
	return m.start(ctx, p, action, commands, nil)
}

// Delete takes a project down and then forgets it. Volumes, and everything
// else in its folder, stay unless volumes is set, which removes the project's
// named and anonymous volumes. An adopted project keeps its files.
func (m *Manager) Delete(ctx context.Context, name string, volumes bool) (store.Operation, error) {
	p, err := m.project(ctx, name)
	if err != nil {
		return store.Operation{}, err
	}
	args := down
	if volumes {
		args = append(args[:len(args):len(args)], "--volumes")
	}
	return m.start(ctx, p, "delete", [][]string{args}, func(ctx context.Context) error {
		if !p.Adopted {
			if err := removeFiles(p); err != nil {
				return err
			}
		}
		return m.store.RemoveProject(ctx, p.Name)
	})
}

// removeFiles deletes what Toyoko wrote. The folder itself goes only when it
// is empty then: ./data and the like hold the app's data.
func removeFiles(p store.Project) error {
	for _, path := range []string{p.File, filepath.Join(p.Dir, envFile)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if left, err := os.ReadDir(p.Dir); err != nil || len(left) > 0 {
		return err
	}
	return os.Remove(p.Dir)
}
