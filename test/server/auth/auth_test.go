package auth_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"toyoko/internal/server/auth"
	"toyoko/internal/server/store"
)

// What a new server lets in.
const first = "admin"

// setup returns a login on a new server and its data directory.
func setup(t *testing.T) (*auth.Manager, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(t.Context(), filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	m, err := auth.New(t.Context(), db, dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return m, dir
}

func readPassword(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "initial-password")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("password file mode = %v, want it private", info.Mode())
	}
	return strings.TrimSpace(string(data))
}

func alive(t *testing.T, m *auth.Manager, token string) bool {
	t.Helper()
	_, done, ok, err := m.Session(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		done()
	}
	return ok
}

func TestLogin(t *testing.T) {
	t.Parallel()
	m, _ := setup(t)
	if _, err := m.Login(t.Context(), "a", "admin", "nope"); !errors.Is(err, auth.ErrWrongPassword) {
		t.Errorf("wrong password = %v", err)
	}
	if _, err := m.Login(t.Context(), "a", "root", first); !errors.Is(err, auth.ErrWrongPassword) {
		t.Errorf("wrong username = %v", err)
	}
	token, err := m.Login(t.Context(), "a", "admin", first)
	if err != nil || !alive(t, m, token) {
		t.Fatalf("login = %v, session alive %t", err, alive(t, m, token))
	}
	if alive(t, m, "made-up") || alive(t, m, "") {
		t.Error("a made-up token is a session")
	}
}

func TestGuessingIsLimited(t *testing.T) {
	t.Parallel()
	m, _ := setup(t)
	for range 10 {
		if _, err := m.Login(t.Context(), "bad", "admin", "guess"); !errors.Is(err, auth.ErrWrongPassword) {
			t.Fatalf("guess = %v", err)
		}
	}
	// Even the right password: otherwise the guesser learns it is right.
	if _, err := m.Login(t.Context(), "bad", "admin", first); !errors.Is(err, auth.ErrTooMany) {
		t.Errorf("11th attempt = %v, want ErrTooMany", err)
	}
	if _, err := m.Login(t.Context(), "admin", "admin", first); err != nil {
		t.Errorf("a guesser locked out the admin: %v", err)
	}
}

func TestLogoutEndsOpenRequests(t *testing.T) {
	t.Parallel()
	// An open terminal is a request that can last for days.
	m, _ := setup(t)
	token, err := m.Login(t.Context(), "a", "admin", first)
	if err != nil {
		t.Fatal(err)
	}
	ctx, done, ok, err := m.Session(context.Background(), token)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	defer done()
	if err := m.Logout(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Error("a request still runs after logging out")
	}
	if alive(t, m, token) {
		t.Error("the token still works after logging out")
	}
}

func TestChangeUsername(t *testing.T) {
	t.Parallel()
	m, dir := setup(t)
	mine, err := m.Login(t.Context(), "a", "admin", first)
	if err != nil {
		t.Fatal(err)
	}
	// Someone at an unlocked browser must not lock its owner out.
	if err := m.ChangeUsername(t.Context(), "a", "wrong", "mallory"); !errors.Is(err, auth.ErrWrongPassword) {
		t.Errorf("without the password = %v", err)
	}
	if err := m.ChangeUsername(t.Context(), "a", first, "mika"); err != nil {
		t.Fatal(err)
	}
	if !alive(t, m, mine) {
		t.Error("changing the username logged its own browser out")
	}
	if _, err := m.Login(t.Context(), "a", "admin", first); !errors.Is(err, auth.ErrWrongPassword) {
		t.Errorf("old username = %v", err)
	}
	if _, err := m.Login(t.Context(), "a", "mika", first); err != nil {
		t.Errorf("new username = %v", err)
	}
	// Reset is for who forgot the login, so the username must be known again.
	if err := m.Reset(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Login(t.Context(), "a", "admin", readPassword(t, dir)); err != nil {
		t.Errorf("after a reset = %v", err)
	}
}

func TestChangePassword(t *testing.T) {
	t.Parallel()
	m, dir := setup(t)
	const next = "correct horse battery"
	stolen, err := m.Login(t.Context(), "thief", "admin", first)
	if err != nil {
		t.Fatal(err)
	}
	ctx, done, _, _ := m.Session(context.Background(), stolen)
	defer done()

	if _, err := m.ChangePassword(t.Context(), "a", "wrong", next); !errors.Is(err, auth.ErrWrongPassword) {
		t.Errorf("without the current password = %v", err)
	}
	if _, err := m.ChangePassword(t.Context(), "a", first, "short"); !errors.Is(err, auth.ErrTooShort) {
		t.Errorf("short password = %v", err)
	}
	if isDefault, err := m.DefaultPassword(t.Context()); !isDefault || err != nil {
		t.Errorf("before the change: default password %t, %v", isDefault, err)
	}
	mine, err := m.ChangePassword(t.Context(), "a", first, next)
	if err != nil {
		t.Fatal(err)
	}
	if !alive(t, m, mine) || alive(t, m, stolen) || ctx.Err() == nil {
		t.Error("only the browser that changed the password may stay logged in")
	}
	if _, err := m.Login(t.Context(), "a", "admin", first); !errors.Is(err, auth.ErrWrongPassword) {
		t.Errorf("old password = %v", err)
	}
	// Everyone knows the default, so nothing may bring it back.
	if isDefault, err := m.DefaultPassword(t.Context()); isDefault || err != nil {
		t.Errorf("after the change: default password %t, %v", isDefault, err)
	}
	if _, err := m.ChangePassword(t.Context(), "a", next, first); !errors.Is(err, auth.ErrTooShort) {
		t.Errorf("back to the default = %v", err)
	}
	if err := m.Reset(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Login(t.Context(), "a", "admin", first); !errors.Is(err, auth.ErrWrongPassword) {
		t.Errorf("default password after a reset = %v", err)
	}
	made := readPassword(t, dir)
	if _, err := m.Login(t.Context(), "a", "admin", made); err != nil || alive(t, m, mine) {
		t.Errorf("after a reset: login %v, old session alive %t", err, alive(t, m, mine))
	}
	if _, err := m.ChangePassword(t.Context(), "a", made, next); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "initial-password")); !errors.Is(err, os.ErrNotExist) {
		t.Error("the made-up password is still on disk after changing it")
	}
}
