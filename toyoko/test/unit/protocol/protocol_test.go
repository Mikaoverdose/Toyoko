package protocol_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/coder/websocket"

	"toyoko/internal/protocol"
)

// connect runs an agent with handler against a server that accepts everyone,
// and returns the server's side.
func connect(t *testing.T, handler http.Handler) (*protocol.Session, context.CancelFunc, <-chan error) {
	t.Helper()
	sessions := make(chan *protocol.Session, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := protocol.Accept(w, r)
		if err != nil {
			t.Error(err)
			return
		}
		sessions <- session
		<-session.Done()
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ended := make(chan error, 1)
	go func() { ended <- protocol.Connect(ctx, u, "secret", handler, func() {}) }()
	select {
	case session := <-sessions:
		t.Cleanup(session.Close)
		return session, cancel, ended
	case err := <-ended:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("agent never connected")
	}
	return nil, nil, nil
}

func wait[T any](t *testing.T, ch <-chan T, what string) (v T) {
	t.Helper()
	select {
	case v = <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal(what)
	}
	return v
}

func TestRequestsReachTheAgent(t *testing.T) {
	session, _, _ := connect(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/echo" {
			// Logs and terminals are WebSockets inside the agent's WebSocket.
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			kind, data, _ := conn.Read(r.Context())
			_ = conn.Write(r.Context(), kind, append([]byte("echo "), data...))
			_ = conn.Close(websocket.StatusNormalClosure, "")
			return
		}
		_, _ = io.WriteString(w, "hello "+r.URL.Path)
	}))
	client := &http.Client{Transport: session.Transport, Timeout: 5 * time.Second}
	res, err := client.Get("http://agent/apps")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if body, _ := io.ReadAll(res.Body); string(body) != "hello /apps" {
		t.Errorf("body = %q", body)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://agent/echo", &websocket.DialOptions{HTTPClient: &http.Client{Transport: session.Transport}})
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Write(ctx, websocket.MessageBinary, []byte("ls")); err != nil {
		t.Fatal(err)
	}
	if _, data, err := conn.Read(ctx); err != nil || string(data) != "echo ls" {
		t.Errorf("read = %q, %v", data, err)
	}
}

func TestEitherSideEndsTheConnection(t *testing.T) {
	hang := make(chan struct{})
	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(hang)
	})
	session, stopAgent, ended := connect(t, handler)
	go func() {
		client := &http.Client{Transport: session.Transport}
		if res, err := client.Get("http://agent/"); err == nil {
			_ = res.Body.Close()
		}
	}()
	time.Sleep(100 * time.Millisecond)
	stopAgent()
	wait(t, session.Done(), "the server did not notice that the agent stopped")
	if err := wait(t, ended, "Connect did not return"); err != nil {
		t.Errorf("stopping on purpose = %v, want no error", err)
	}
	wait(t, hang, "a request outlived its connection")

	session, _, ended = connect(t, http.NotFoundHandler())
	session.Close()
	// An error, so that the agent logs it and connects again.
	if err := wait(t, ended, "the agent did not notice that the server closed"); err == nil {
		t.Error("Connect = nil after the server hung up, want an error")
	}
}

func TestRefusals(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{"unknown token", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer secret" {
				t.Errorf("authorization = %q", r.Header.Get("Authorization"))
			}
			w.WriteHeader(http.StatusUnauthorized)
		}, protocol.ErrToken},
		{"other version", func(w http.ResponseWriter, r *http.Request) {
			if !protocol.CheckVersion(w, r) {
				t.Error("an agent of the same version was refused")
			}
			r.Header.Set("Toyoko-Protocol", "999")
			protocol.CheckVersion(w, r)
		}, protocol.ErrVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			err := protocol.Connect(t.Context(), u, "secret", http.NotFoundHandler(), func() { t.Error("connected") })
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
