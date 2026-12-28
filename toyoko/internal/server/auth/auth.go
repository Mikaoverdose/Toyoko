// Package auth is the login: one account, and a cookie per browser.
package auth

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"toyoko/internal/server/store"
)

var (
	// ErrWrongPassword also stands for a wrong username: which of the two it
	// was is nobody's business.
	ErrWrongPassword = errors.New("wrong password")
	ErrTooMany       = errors.New("too many attempts")
	ErrTooShort      = fmt.Errorf("the password needs at least %d characters", minPassword)
)

const (
	defaultUsername = "admin"
	// defaultPassword works until another one is set. It is shorter than
	// minPassword, so nobody can go back to it.
	defaultPassword = "admin"
	minPassword     = 12
	// SessionLength is how long a browser stays logged in.
	SessionLength = 30 * 24 * time.Hour

	// One address may be wrong this often per window.
	maxFailures   = 10
	failureWindow = 15 * time.Minute

	// What OWASP recommends for PBKDF2 with SHA-256.
	iterations = 600_000
	keyLength  = 32

	// Where Reset leaves the password it made up.
	initialPasswordFile = "initial-password"
)

// Manager is safe for concurrent use.
type Manager struct {
	store *store.Store
	dir   string
	log   *slog.Logger
	// hashing limits how much CPU a flood of logins can take.
	hashing chan struct{}

	mu       sync.Mutex
	failures map[string]failure
	// open holds the requests each session has running. A terminal can stay
	// open for days, and must not outlive the login it was opened with.
	open map[string]map[*context.CancelFunc]bool
}

type failure struct {
	count int
	since time.Time
}

// New returns the login. A new server has no password stored, which means
// that defaultPassword works.
func New(ctx context.Context, s *store.Store, dir string, log *slog.Logger) (*Manager, error) {
	m := &Manager{
		store: s, dir: dir, log: log, hashing: make(chan struct{}, 2),
		failures: map[string]failure{}, open: map[string]map[*context.CancelFunc]bool{},
	}
	isDefault, err := m.DefaultPassword(ctx)
	if err != nil {
		return nil, err
	}
	if isDefault {
		log.Warn("the username and password are both admin; change the password in Settings")
	}
	return m, nil
}

// DefaultPassword reports whether the password was never changed.
func (m *Manager) DefaultPassword(ctx context.Context) (bool, error) {
	_, err := m.store.Password(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return true, nil
	}
	return false, err
}

// Username returns the current username.
func (m *Manager) Username(ctx context.Context) (string, error) {
	name, err := m.store.Username(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return defaultUsername, nil
	}
	return name, err
}

// Reset goes back to the default username, sets a new random password, writes
// it to a file and logs everyone out.
func (m *Manager) Reset(ctx context.Context) error {
	password := rand.Text()
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	path := filepath.Join(m.dir, initialPasswordFile)
	// First the file: a password that nobody knows would lock everyone out.
	if err := os.WriteFile(path, []byte(password+"\n"), 0o600); err != nil {
		return fmt.Errorf("write password: %w", err)
	}
	if err := m.store.SetUsername(ctx, defaultUsername); err != nil {
		return err
	}
	if err := m.store.SetPassword(ctx, hash); err != nil {
		return err
	}
	m.log.Info("made a new password; log in with it as admin and change it in Settings", slog.String("file", path))
	return nil
}

// Login checks the username and password and starts a session. address is who is asking.
func (m *Manager) Login(ctx context.Context, address, name, password string) (token string, err error) {
	username, err := m.Username(ctx)
	if err != nil {
		return "", err
	}
	if err := m.check(ctx, address, password, name == username); err != nil {
		return "", err
	}
	return m.startSession(ctx)
}

// check counts the attempt before it hashes, so that attempts sent all at
// once are limited too. With the wrong username it fails like it does with
// the wrong password, and takes as long.
func (m *Manager) check(ctx context.Context, address, password string, rightName bool) error {
	if !m.attempt(address) {
		return ErrTooMany
	}
	hash, err := m.store.Password(ctx)
	isDefault := errors.Is(err, store.ErrNotFound)
	if err != nil && !isDefault {
		return err
	}
	select {
	case m.hashing <- struct{}{}:
		defer func() { <-m.hashing }()
	case <-ctx.Done():
		return ctx.Err()
	}
	ok := password == defaultPassword
	if !isDefault {
		if ok, err = matches(hash, password); err != nil {
			return err
		}
	}
	if !ok || !rightName {
		return ErrWrongPassword
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.failures, address)
	return nil
}

func (m *Manager) attempt(address string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for a, f := range m.failures {
		if now.Sub(f.since) > failureWindow {
			delete(m.failures, a)
		}
	}
	f, ok := m.failures[address]
	if !ok {
		f.since = now
	}
	if f.count >= maxFailures {
		return false
	}
	f.count++
	m.failures[address] = f
	return true
}

func (m *Manager) startSession(ctx context.Context) (string, error) {
	token := rand.Text()
	return token, m.store.AddSession(ctx, Hash(token), time.Now().Add(SessionLength))
}

// Session returns a context for a request of the session with this token. It
// ends when the session does. ok is false when there is no such session. The
// caller must call done.
func (m *Manager) Session(ctx context.Context, token string) (_ context.Context, done func(), ok bool, err error) {
	hash := Hash(token)
	ctx, cancel := context.WithCancel(ctx)
	// Registered before looking, so a logout in between is not missed.
	m.mu.Lock()
	if m.open[hash] == nil {
		m.open[hash] = map[*context.CancelFunc]bool{}
	}
	m.open[hash][&cancel] = true
	m.mu.Unlock()
	done = func() {
		cancel()
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.open[hash], &cancel)
		if len(m.open[hash]) == 0 {
			delete(m.open, hash)
		}
	}
	if ok, err = m.store.HasSession(ctx, hash); err != nil || !ok {
		done()
		return nil, nil, false, err
	}
	return ctx, done, true, nil
}

// Logout ends a session and everything it has open.
func (m *Manager) Logout(ctx context.Context, token string) error {
	hash := Hash(token)
	err := m.store.RemoveSession(ctx, hash)
	m.mu.Lock()
	defer m.mu.Unlock()
	for cancel := range m.open[hash] {
		(*cancel)()
	}
	return err
}

// ChangeUsername needs the password, like ChangePassword, so that an open
// browser alone can't lock its owner out.
func (m *Manager) ChangeUsername(ctx context.Context, address, password, name string) error {
	if err := m.check(ctx, address, password, true); err != nil {
		return err
	}
	return m.store.SetUsername(ctx, name)
}

// ChangePassword logs everyone out and returns a new session for the browser
// that asked.
func (m *Manager) ChangePassword(ctx context.Context, address, current, next string) (token string, err error) {
	if len([]rune(next)) < minPassword {
		return "", ErrTooShort
	}
	if err := m.check(ctx, address, current, true); err != nil {
		return "", err
	}
	hash, err := hashPassword(next)
	if err != nil {
		return "", err
	}
	if err := m.store.SetPassword(ctx, hash); err != nil {
		return "", err
	}
	if err := os.Remove(filepath.Join(m.dir, initialPasswordFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		m.log.Warn("remove the old password file", slog.Any("err", err))
	}
	token, err = m.startSession(context.WithoutCancel(ctx))
	// Last, because this ends the request that is asking, too.
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, requests := range m.open {
		for cancel := range requests {
			(*cancel)()
		}
	}
	return token, err
}

// Hash is how tokens are stored. They are long and random, so unlike
// passwords they need no slow hash.
func Hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, keyLength)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	encode := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iterations, encode(salt), encode(key)), nil
}

func matches(hash, password string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false, errors.New("the stored password hash is damaged")
	}
	var rounds int
	_, err := fmt.Sscanf(parts[1], "%d", &rounds)
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[2])
	want, keyErr := base64.RawStdEncoding.DecodeString(parts[3])
	if err := errors.Join(err, saltErr, keyErr); err != nil {
		return false, fmt.Errorf("the stored password hash is damaged: %w", err)
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, rounds, len(want))
	if err != nil {
		return false, fmt.Errorf("hash password: %w", err)
	}
	return subtle.ConstantTimeCompare(key, want) == 1, nil
}
