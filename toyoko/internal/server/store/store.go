// Package store keeps the server's own data in SQLite: the username and
// password, who is logged in, and the hosts. Passwords and tokens are only stored hashed.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"toyoko/internal/sqlite"
)

var ErrNotFound = errors.New("not found")

// Host is one machine with an agent.
type Host struct {
	ID        string
	Name      string
	CreatedAt time.Time
	// LastSeen is when its agent was last connected, zero if never.
	LastSeen time.Time
}

var migrations = []string{
	`CREATE TABLE settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	) STRICT;
	CREATE TABLE sessions (
		hash       TEXT PRIMARY KEY,
		expires_at INTEGER NOT NULL
	) STRICT;
	CREATE TABLE hosts (
		id         TEXT PRIMARY KEY,
		name       TEXT NOT NULL,
		token_hash TEXT NOT NULL UNIQUE,
		created_at INTEGER NOT NULL,
		last_seen  INTEGER NOT NULL DEFAULT 0
	) STRICT;`,
}

// Store is safe for concurrent use.
type Store struct {
	db *sql.DB
}

// Open opens the database at path, which must be absolute, creating or
// upgrading it as needed.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sqlite.Open(ctx, path, migrations)
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

const (
	usernameKey = "username"
	passwordKey = "password"

	setSetting = "INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value"
)

// Username returns the username, or ErrNotFound while the default one is in
// use.
func (s *Store) Username(ctx context.Context) (string, error) {
	return s.setting(ctx, usernameKey)
}

func (s *Store) SetUsername(ctx context.Context, name string) error {
	if _, err := s.db.ExecContext(ctx, setSetting, usernameKey, name); err != nil {
		return fmt.Errorf("set username: %w", err)
	}
	return nil
}

// Password returns the password's hash, or ErrNotFound while the default one
// is in use.
func (s *Store) Password(ctx context.Context) (string, error) {
	return s.setting(ctx, passwordKey)
}

func (s *Store) setting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get %s: %w", key, err)
	}
	return value, nil
}

// SetPassword replaces the password's hash and ends every session, so that a
// stolen one stops working.
func (s *Store) SetPassword(ctx context.Context, hash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // does nothing after Commit
	if _, err := tx.ExecContext(ctx, setSetting, passwordKey, hash); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}
	return tx.Commit()
}

// AddSession records a session and drops the expired ones.
func (s *Store) AddSession(ctx context.Context, hash string, expires time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", time.Now().Unix()); err != nil {
		return fmt.Errorf("drop old sessions: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO sessions (hash, expires_at) VALUES (?, ?)", hash, expires.Unix()); err != nil {
		return fmt.Errorf("add session: %w", err)
	}
	return nil
}

// HasSession reports whether a session exists and has not expired.
func (s *Store) HasSession(ctx context.Context, hash string) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sessions WHERE hash = ? AND expires_at > ?)", hash, time.Now().Unix()).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("get session: %w", err)
	}
	return found, nil
}

func (s *Store) RemoveSession(ctx context.Context, hash string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE hash = ?", hash); err != nil {
		return fmt.Errorf("remove session: %w", err)
	}
	return nil
}

// AddHost records a host. Its agent proves itself with the token.
func (s *Store) AddHost(ctx context.Context, h Host, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO hosts (id, name, token_hash, created_at) VALUES (?, ?, ?, ?)", h.ID, h.Name, tokenHash, h.CreatedAt.Unix())
	if err != nil {
		return fmt.Errorf("add host: %w", err)
	}
	return nil
}

// Hosts lists every host by name.
func (s *Store) Hosts(ctx context.Context) ([]Host, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, created_at, last_seen FROM hosts ORDER BY name, id")
	if err != nil {
		return nil, fmt.Errorf("list hosts: %w", err)
	}
	defer rows.Close()
	var hosts []Host
	for rows.Next() {
		var h Host
		var created, seen int64
		if err := rows.Scan(&h.ID, &h.Name, &created, &seen); err != nil {
			return nil, fmt.Errorf("list hosts: %w", err)
		}
		h.CreatedAt = time.Unix(created, 0)
		if seen != 0 {
			h.LastSeen = time.Unix(seen, 0)
		}
		hosts = append(hosts, h)
	}
	return hosts, rows.Err()
}

// HostByToken returns the ID of the host a token belongs to, or ErrNotFound.
func (s *Store) HostByToken(ctx context.Context, tokenHash string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, "SELECT id FROM hosts WHERE token_hash = ?", tokenHash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get host by token: %w", err)
	}
	return id, nil
}

// SetHostToken replaces a host's token; the old one stops working.
func (s *Store) SetHostToken(ctx context.Context, id, tokenHash string) error {
	return s.changeHost(ctx, "UPDATE hosts SET token_hash = ? WHERE id = ?", tokenHash, id)
}

func (s *Store) SetHostSeen(ctx context.Context, id string, at time.Time) error {
	return s.changeHost(ctx, "UPDATE hosts SET last_seen = ? WHERE id = ?", at.Unix(), id)
}

func (s *Store) RemoveHost(ctx context.Context, id string) error {
	return s.changeHost(ctx, "DELETE FROM hosts WHERE id = ?", id)
}

func (s *Store) changeHost(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("change host: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrNotFound, err)
	}
	return nil
}
