// Package hosts knows every machine and which of them have their agent
// connected right now, and passes requests on to them.
package hosts

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"os"
	"strings"
	"sync"
	"time"

	"toyoko/internal/protocol"
	"toyoko/toyoko/toyoko-server/internal/auth"
	"toyoko/toyoko/toyoko-server/internal/store"
)

// ErrOffline means that a host's agent is not connected.
var ErrOffline = errors.New("host is offline")

// localName is what the host made by AddLocal is called.
const localName = "local"

// Host is a machine and whether its agent is connected.
type Host struct {
	store.Host
	Online bool
}

// Registry is safe for concurrent use. Close it on shutdown.
type Registry struct {
	store *store.Store
	log   *slog.Logger

	// mu also covers checking a token and adding its session, so that a
	// revoked token can't slip in between.
	mu       sync.Mutex
	sessions map[string]*protocol.Session
}

func New(s *store.Store, log *slog.Logger) *Registry {
	return &Registry{store: s, log: log, sessions: map[string]*protocol.Session{}}
}

// Close disconnects every agent.
func (r *Registry) Close() {
	r.mu.Lock()
	sessions := r.sessions
	r.sessions = map[string]*protocol.Session{}
	r.mu.Unlock()
	var wg sync.WaitGroup
	for _, session := range sessions {
		wg.Go(session.Close)
	}
	wg.Wait()
}

// List returns every host by name.
func (r *Registry) List(ctx context.Context) ([]Host, error) {
	stored, err := r.store.Hosts(ctx)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	hosts := make([]Host, 0, len(stored))
	for _, h := range stored {
		hosts = append(hosts, Host{Host: h, Online: r.sessions[h.ID] != nil})
	}
	return hosts, nil
}

// Add records a host and returns its ID and the token its agent needs. The
// token can't be read again later.
func (r *Registry) Add(ctx context.Context, name string) (id, token string, err error) {
	token = rand.Text()
	id, err = r.add(ctx, name, token)
	return id, token, err
}

func (r *Registry) add(ctx context.Context, name, token string) (string, error) {
	id := strings.ToLower(rand.Text()[:10])
	return id, r.store.AddHost(ctx, store.Host{ID: id, Name: name, CreatedAt: time.Now()}, auth.Hash(token))
}

// AddLocal makes a host for the agent on the server's own machine and leaves
// its token in file, so that nobody has to copy one. It does so only once:
// when the file exists, the user may have removed the host on purpose.
func (r *Registry) AddLocal(ctx context.Context, file string) error {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		token := rand.Text()
		if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
			return fmt.Errorf("write the local agent's token: %w", err)
		}
		_, err := r.add(ctx, localName, token)
		return err
	}
	if err != nil {
		return fmt.Errorf("read the local agent's token: %w", err)
	}
	// A new database next to an old token: the agent still uses that token.
	hosts, err := r.store.Hosts(ctx)
	if token := strings.TrimSpace(string(data)); err == nil && len(hosts) == 0 && token != "" {
		_, err = r.add(ctx, localName, token)
	}
	return err
}

// Renew replaces a host's token and disconnects the agent that has the old
// one.
func (r *Registry) Renew(ctx context.Context, id string) (token string, err error) {
	token = rand.Text()
	return token, r.revoke(id, func() error { return r.store.SetHostToken(ctx, id, auth.Hash(token)) })
}

// Remove forgets a host and disconnects its agent. Its containers keep
// running.
func (r *Registry) Remove(ctx context.Context, id string) error {
	return r.revoke(id, func() error { return r.store.RemoveHost(ctx, id) })
}

func (r *Registry) revoke(id string, change func() error) error {
	r.mu.Lock()
	err := change()
	session := r.sessions[id]
	if err == nil {
		delete(r.sessions, id)
	}
	r.mu.Unlock()
	if err == nil && session != nil {
		session.Close()
	}
	return err
}

// Connect is where agents connect. It returns when the agent is gone.
func (r *Registry) Connect(w http.ResponseWriter, req *http.Request) {
	token := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
	// Before the version check, so that strangers learn nothing.
	if _, err := r.store.HostByToken(req.Context(), auth.Hash(token)); err != nil {
		r.log.Warn("refused an agent", slog.String("address", req.RemoteAddr), slog.Any("err", err))
		http.Error(w, "unknown token", http.StatusUnauthorized)
		return
	}
	if !protocol.CheckVersion(w, req) {
		r.log.Warn("refused an agent of another version", slog.String("address", req.RemoteAddr))
		return
	}
	session, err := protocol.Accept(w, req)
	if err != nil {
		r.log.Warn("agent connection", slog.Any("err", err))
		return
	}
	defer session.Close()
	id, old, err := r.join(token, session)
	if err != nil {
		r.log.Warn("agent connection", slog.Any("err", err))
		return
	}
	log := r.log.With(slog.String("host", id))
	if old != nil {
		// Usually the same agent, back before its dead connection was noticed.
		log.Warn("agent connected again; closing its older connection")
		old.Close()
	}
	log.Info("agent connected", slog.String("address", req.RemoteAddr))

	<-session.Done()
	r.mu.Lock()
	if r.sessions[id] == session {
		delete(r.sessions, id)
	}
	r.mu.Unlock()
	r.seen(id)
	log.Info("agent disconnected")
}

// join adds a session, after checking the token once more under the lock.
func (r *Registry) join(token string, session *protocol.Session) (id string, old *protocol.Session, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, err = r.store.HostByToken(context.Background(), auth.Hash(token))
	if err != nil {
		return "", nil, err
	}
	if err := r.store.SetHostSeen(context.Background(), id, time.Now()); err != nil {
		return "", nil, err
	}
	old = r.sessions[id]
	r.sessions[id] = session
	return id, old, nil
}

func (r *Registry) seen(id string) {
	err := r.store.SetHostSeen(context.Background(), id, time.Now())
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		r.log.Warn("record host", slog.Any("err", err))
	}
}

// passedOn are the headers of an agent's answer that reach the browser. An
// agent on a machine that was broken into must not be able to set cookies or
// loosen the page's security policy here, where the other hosts are managed.
var passedOn = map[string]bool{
	"Content-Type": true, "Content-Length": true, "Cache-Control": true,
	"Connection": true, "Upgrade": true, "Sec-Websocket-Accept": true,
	"Sec-Websocket-Extensions": true, "Sec-Websocket-Protocol": true,
}

// Forward sends a request to a host's agent as /api/ plus path, and its
// answer back, WebSockets included. fail answers when there is none.
func (r *Registry) Forward(w http.ResponseWriter, req *http.Request, id, path string, fail func(http.ResponseWriter, error)) {
	r.mu.Lock()
	session := r.sessions[id]
	r.mu.Unlock()
	if session == nil {
		fail(w, ErrOffline)
		return
	}
	proxy := httputil.ReverseProxy{
		Transport: session.Transport,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Scheme, p.Out.URL.Host, p.Out.Host = "http", "agent", "agent"
			p.Out.URL.Path, p.Out.URL.RawPath = "/api/"+path, ""
			// The login is the server's business, and so was checking Origin.
			p.Out.Header.Del("Cookie")
			p.Out.Header.Del("Authorization")
			p.Out.Header.Del("Origin")
		},
		ModifyResponse: func(res *http.Response) error {
			for name := range res.Header {
				if !passedOn[name] {
					res.Header.Del(name)
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, req *http.Request, err error) {
			if req.Context().Err() != nil {
				return // the browser is gone
			}
			r.log.Warn("host request", slog.String("host", id), slog.Any("err", err))
			fail(w, err)
		},
		ErrorLog: slog.NewLogLogger(r.log.Handler(), slog.LevelDebug),
	}
	proxy.ServeHTTP(w, req)
}
