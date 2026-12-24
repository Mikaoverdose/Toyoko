// Package protocol is how an agent and the server talk.
//
// The agent dials the server over a WebSocket, so its machine needs no open
// port. Many connections then share that one socket (yamux), all opened by the
// server: each carries plain HTTP to the agent's API, including the
// WebSockets for logs and terminals.
package protocol

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"
)

const (
	// Version changes whenever an agent and a server of different ages could
	// misunderstand each other. The server refuses any other version.
	Version = 1
	// ConnectPath is where agents connect.
	ConnectPath = "/api/agent/connect"

	versionHeader = "Toyoko-Protocol"
	dialTimeout   = 30 * time.Second
	// A machine that lost its power says no goodbye. It counts as offline when
	// a keepalive gets no answer: after at most the sum of both.
	keepAlive   = 10 * time.Second
	keepTimeout = 10 * time.Second
)

// Errors the agent can explain to its user.
var (
	ErrToken   = errors.New("the server does not know this token")
	ErrVersion = errors.New("the server runs another version of Toyoko; update both to the same one")
)

func config() *yamux.Config {
	c := yamux.DefaultConfig()
	c.KeepAliveInterval = keepAlive
	c.ConnectionWriteTimeout = keepTimeout
	// Its log only repeats errors that callers get anyway.
	c.LogOutput = io.Discard
	return c
}

// Connect connects an agent to the server and answers the server's requests
// with handler. It returns when the connection ends or ctx does. connected is
// called once the server has let the agent in.
func Connect(ctx context.Context, server *url.URL, token string, handler http.Handler, connected func()) error {
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	header := http.Header{
		"Authorization": {"Bearer " + token},
		versionHeader:   {strconv.Itoa(Version)},
	}
	conn, res, err := websocket.Dial(dialCtx, server.JoinPath(ConnectPath).String(), &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		if res != nil {
			switch res.StatusCode {
			case http.StatusUnauthorized:
				return ErrToken
			case http.StatusUpgradeRequired:
				return ErrVersion
			}
		}
		return fmt.Errorf("connect to %s: %w", server.Redacted(), err)
	}
	session, err := yamux.Server(websocket.NetConn(ctx, conn, websocket.MessageBinary), config())
	if err != nil {
		return errors.Join(err, conn.CloseNow())
	}
	connected()
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: dialTimeout}
	stop := context.AfterFunc(ctx, func() { _ = session.Close() })
	defer stop()
	err = srv.Serve(session)
	// Requests that are still running must not outlive the connection.
	_ = srv.Close()
	if ctx.Err() != nil {
		return nil
	}
	if errors.Is(err, yamux.ErrSessionShutdown) || errors.Is(err, io.EOF) {
		return errors.New("the server closed the connection")
	}
	return err
}

// CheckVersion answers an agent of another version, and reports whether it
// may go on.
func CheckVersion(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get(versionHeader) == strconv.Itoa(Version) {
		return true
	}
	http.Error(w, "this agent speaks another protocol version", http.StatusUpgradeRequired)
	return false
}

// Session is a connected agent, seen from the server.
type Session struct {
	mux *yamux.Session
	// Transport sends HTTP requests to the agent.
	Transport *http.Transport
}

// Accept upgrades an agent's request. The caller has checked its token and
// version, and must Close the session.
func Accept(w http.ResponseWriter, r *http.Request) (*Session, error) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil, fmt.Errorf("agent websocket: %w", err)
	}
	// Not the request's context: that one ends with the HTTP server's
	// bookkeeping, while the session has its own life and Close.
	mux, err := yamux.Client(websocket.NetConn(context.Background(), conn, websocket.MessageBinary), config())
	if err != nil {
		return nil, errors.Join(err, conn.CloseNow())
	}
	return &Session{mux: mux, Transport: &http.Transport{
		DialContext:        func(context.Context, string, string) (net.Conn, error) { return mux.Open() },
		DisableCompression: true,
		IdleConnTimeout:    time.Minute,
	}}, nil
}

// Done is closed when the agent is gone.
func (s *Session) Done() <-chan struct{} { return s.mux.CloseChan() }

// Close disconnects the agent.
func (s *Session) Close() {
	// It only fails when the connection is already gone.
	_ = s.mux.Close()
	s.Transport.CloseIdleConnections()
}
