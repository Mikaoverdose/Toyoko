// Package store keeps Toyoko's own data in SQLite: which compose projects it
// manages and what it did to them. The compose files themselves live on disk.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"time"

	_ "modernc.org/sqlite" // database/sql driver, pure Go
)

var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
)

// Project is a compose project Toyoko manages.
type Project struct {
	Name string
	// Dir is the folder compose runs in; File is the compose file's path.
	Dir  string
	File string
	// Adopted projects were started outside Toyoko and keep their own folder.
	Adopted bool
}

// Status is how far an operation got.
type Status string

const (
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
)

// Operation is one compose command Toyoko ran on a project.
type Operation struct {
	ID        int64
	Project   string
	Action    string
	Status    Status
	StartedAt time.Time
	// FinishedAt is zero while the operation runs.
	FinishedAt time.Time
}

// keepOperations is how many operations are kept per project.
const keepOperations = 50

// migrations run in order, each once. Only ever append to this list.
var migrations = []string{
	`CREATE TABLE projects (
		name    TEXT PRIMARY KEY,
		dir     TEXT NOT NULL,
		file    TEXT NOT NULL,
		adopted INTEGER NOT NULL
	) STRICT;
	CREATE TABLE operations (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		project     TEXT NOT NULL,
		action      TEXT NOT NULL,
		status      TEXT NOT NULL,
		output      TEXT NOT NULL DEFAULT '',
		started_at  INTEGER NOT NULL,
		finished_at INTEGER NOT NULL DEFAULT 0
	) STRICT;
	CREATE INDEX operations_project ON operations (project, id);`,
}

// Store is safe for concurrent use.
type Store struct {
	db *sql.DB
}

// Open opens the database at path, which must be absolute, creating or
// upgrading it as needed.
func Open(ctx context.Context, path string) (*Store, error) {
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// SQLite has one writer; one connection avoids "database is locked".
	db.SetMaxOpenConns(1)
	if err := migrate(ctx, db); err != nil {
		return nil, errors.Join(fmt.Errorf("open database %s: %w", path, err), db.Close())
	}
	return &Store{db: db}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("created by a newer Toyoko (schema %d, this one knows %d)", version, len(migrations))
	}
	for i, migration := range migrations[version:] {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		script := fmt.Sprintf("%s\nPRAGMA user_version = %d;", migration, version+i+1)
		if _, err := tx.ExecContext(ctx, script); err != nil {
			return errors.Join(fmt.Errorf("migration %d: %w", version+i+1, err), tx.Rollback())
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

// AddProject returns ErrExists if a project with that name is managed already.
func (s *Store) AddProject(ctx context.Context, p Project) error {
	res, err := s.db.ExecContext(ctx,
		"INSERT INTO projects (name, dir, file, adopted) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING",
		p.Name, p.Dir, p.File, p.Adopted)
	if err != nil {
		return fmt.Errorf("add project %s: %w", p.Name, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrExists, err)
	}
	return nil
}

// Project returns ErrNotFound for a project Toyoko does not manage.
func (s *Store) Project(ctx context.Context, name string) (Project, error) {
	p := Project{Name: name}
	err := s.db.QueryRowContext(ctx, "SELECT dir, file, adopted FROM projects WHERE name = ?", name).
		Scan(&p.Dir, &p.File, &p.Adopted)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, fmt.Errorf("get project %s: %w", name, err)
	}
	return p, nil
}

// Projects lists every managed project by name.
func (s *Store) Projects(ctx context.Context) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name, dir, file, adopted FROM projects ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.Name, &p.Dir, &p.File, &p.Adopted); err != nil {
			return nil, fmt.Errorf("list projects: %w", err)
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

// RemoveProject forgets a project. Its operations stay as history.
func (s *Store) RemoveProject(ctx context.Context, name string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM projects WHERE name = ?", name); err != nil {
		return fmt.Errorf("remove project %s: %w", name, err)
	}
	return nil
}

// StartOperation records a running operation and drops the project's oldest.
func (s *Store) StartOperation(ctx context.Context, project, action string) (Operation, error) {
	op := Operation{Project: project, Action: action, Status: Running, StartedAt: time.Now()}
	res, err := s.db.ExecContext(ctx,
		"INSERT INTO operations (project, action, status, started_at) VALUES (?, ?, ?, ?)",
		project, action, Running, op.StartedAt.UnixMilli())
	if err != nil {
		return Operation{}, fmt.Errorf("start operation: %w", err)
	}
	if op.ID, err = res.LastInsertId(); err != nil {
		return Operation{}, fmt.Errorf("start operation: %w", err)
	}
	_, err = s.db.ExecContext(ctx,
		"DELETE FROM operations WHERE project = ?1 AND id NOT IN (SELECT id FROM operations WHERE project = ?1 ORDER BY id DESC LIMIT ?2)",
		project, keepOperations)
	if err != nil {
		return Operation{}, fmt.Errorf("prune operations: %w", err)
	}
	return op, nil
}

// FinishOperation records how an operation ended.
func (s *Store) FinishOperation(ctx context.Context, op Operation, output string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE operations SET status = ?, output = ?, finished_at = ? WHERE id = ?",
		op.Status, output, op.FinishedAt.UnixMilli(), op.ID)
	if err != nil {
		return fmt.Errorf("finish operation %d: %w", op.ID, err)
	}
	return nil
}

// FailInterrupted marks operations a previous run left unfinished as failed.
func (s *Store) FailInterrupted(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE operations SET status = ?, finished_at = started_at, output = ? WHERE status = ?",
		Failed, "Toyoko stopped before this finished.\n", Running)
	if err != nil {
		return fmt.Errorf("fail interrupted operations: %w", err)
	}
	return nil
}

const operationColumns = "id, project, action, status, started_at, finished_at"

func scanOperation(scan func(...any) error, extra ...any) (Operation, error) {
	var op Operation
	var started, finished int64
	err := scan(append([]any{&op.ID, &op.Project, &op.Action, &op.Status, &started, &finished}, extra...)...)
	op.StartedAt = time.UnixMilli(started)
	if finished != 0 {
		op.FinishedAt = time.UnixMilli(finished)
	}
	return op, err
}

// Operation returns one operation and its output.
func (s *Store) Operation(ctx context.Context, id int64) (Operation, string, error) {
	var output string
	row := s.db.QueryRowContext(ctx, "SELECT "+operationColumns+", output FROM operations WHERE id = ?", id)
	op, err := scanOperation(row.Scan, &output)
	if errors.Is(err, sql.ErrNoRows) {
		return Operation{}, "", ErrNotFound
	}
	if err != nil {
		return Operation{}, "", fmt.Errorf("get operation %d: %w", id, err)
	}
	return op, output, nil
}

// Operations lists the newest operations first, of one project or, with
// project empty, of all.
func (s *Store) Operations(ctx context.Context, project string, limit int) ([]Operation, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT "+operationColumns+" FROM operations WHERE ?1 = '' OR project = ?1 ORDER BY id DESC LIMIT ?2", project, limit)
	if err != nil {
		return nil, fmt.Errorf("list operations: %w", err)
	}
	defer rows.Close()
	var ops []Operation
	for rows.Next() {
		op, err := scanOperation(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("list operations: %w", err)
		}
		ops = append(ops, op)
	}
	return ops, rows.Err()
}
