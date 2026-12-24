package api_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"toyoko/toyoko/toyoko-agent/internal/api"
	"toyoko/toyoko/toyoko-agent/internal/node"
)

func newStreamNode() *fakeNode {
	return &fakeNode{
		logs:       make(chan node.LogLine),
		stats:      make(chan node.Stats),
		streamDone: make(chan struct{}),
	}
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestLogsStream(t *testing.T) {
	ctx, n := testContext(t), newStreamNode()
	conn := dial(t, ctx, n, "/api/containers/a1/logs?tail=50")

	n.logs <- node.LogLine{Stream: "stderr", Time: "2026-12-23T10:00:00Z", Text: "boom"}
	var got api.LogLine
	if err := wsjson.Read(ctx, conn, &got); err != nil {
		t.Fatal(err)
	}
	if want := (api.LogLine{Stream: "stderr", Time: "2026-12-23T10:00:00Z", Text: "boom"}); got != want {
		t.Errorf("line = %+v, want %+v", got, want)
	}
	if n.tail != 50 {
		t.Errorf("tail = %d, want the 50 that was asked for", n.tail)
	}
	if err := conn.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Fatal(err)
	}
	waitDone(t, n.streamDone, "log stream still running after the socket closed")
}

func TestStatsStream(t *testing.T) {
	ctx, n := testContext(t), newStreamNode()
	conn := dial(t, ctx, n, "/api/containers/a1/stats")

	n.stats <- node.Stats{Time: time.UnixMilli(1500), CPU: 12.5, Memory: 10, MemoryLimit: 20, NetworkRx: 3, NetworkTx: 4}
	var got api.Stats
	if err := wsjson.Read(ctx, conn, &got); err != nil {
		t.Fatal(err)
	}
	if want := (api.Stats{Time: 1500, CPU: 12.5, Memory: 10, MemoryLimit: 20, NetworkRx: 3, NetworkTx: 4}); got != want {
		t.Errorf("stats = %+v, want %+v", got, want)
	}
	if err := conn.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Fatal(err)
	}
	waitDone(t, n.streamDone, "stats stream still running after the socket closed")
}

func TestStreamCloseReason(t *testing.T) {
	// The drawer shows the close reason, and it has to tell "the container
	// stopped" from a failure, without leaking Docker's raw error.
	tests := []struct {
		name   string
		err    error
		code   websocket.StatusCode
		reason string
	}{
		{"container stopped", nil, websocket.StatusNormalClosure, ""},
		{"container gone", node.ErrNotFound, websocket.StatusInternalError, "container not found"},
		{"docker failure", errors.New("dial unix /var/run/docker.sock"), websocket.StatusInternalError, "docker request failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, n := testContext(t), newStreamNode()
			n.streamErr = tt.err
			close(n.logs)
			_, _, err := dial(t, ctx, n, "/api/containers/a1/logs").Read(ctx)
			var closed websocket.CloseError
			if !errors.As(err, &closed) || closed.Code != tt.code || closed.Reason != tt.reason {
				t.Errorf("close = %v, want %v %q", err, tt.code, tt.reason)
			}
		})
	}
}

func TestStreamBadRequests(t *testing.T) {
	// Only sh and bash may be started: the shell name becomes a command.
	tests := []struct {
		path string
		want int
	}{
		{"/api/containers/a1/logs?tail=0", http.StatusBadRequest},
		{"/api/containers/a1/logs?tail=all", http.StatusBadRequest},
		{"/api/containers/a1/logs?tail=999999", http.StatusBadRequest},
		{"/api/containers/..a1/logs", http.StatusNotFound},
		{"/api/containers/..a1/stats", http.StatusNotFound},
		{"/api/containers/..a1/terminal?shell=sh", http.StatusNotFound},
		{"/api/containers/a1/terminal", http.StatusBadRequest},
		{"/api/containers/a1/terminal?shell=reboot", http.StatusBadRequest},
		{"/api/containers/a1/terminal?shell=/bin/sh", http.StatusBadRequest},
		{"/api/containers/a1/terminal?shell=sh&cols=0", http.StatusBadRequest},
		{"/api/containers/a1/terminal?shell=sh&rows=-1", http.StatusBadRequest},
	}
	for _, tt := range tests {
		n := newStreamNode()
		if rec := do(newTestServer(t, n), "GET", tt.path, nil); rec.Code != tt.want {
			t.Errorf("GET %s = %d, want %d", tt.path, rec.Code, tt.want)
		}
		if len(n.calls) != 0 {
			t.Errorf("GET %s reached the node: %v", tt.path, n.calls)
		}
	}
}

// fakeTerminal echoes keystrokes back and exits when it reads "exit".
type fakeTerminal struct {
	*io.PipeReader
	out    *io.PipeWriter
	sizes  chan string
	closed chan struct{}
	once   sync.Once
}

func newFakeTerminal() *fakeTerminal {
	r, w := io.Pipe()
	return &fakeTerminal{PipeReader: r, out: w, sizes: make(chan string, 1), closed: make(chan struct{})}
}

func (f *fakeTerminal) Write(p []byte) (int, error) {
	if string(p) == "exit" {
		return len(p), f.out.Close()
	}
	return f.out.Write(p)
}

func (f *fakeTerminal) Resize(_ context.Context, cols, rows uint) error {
	f.sizes <- fmt.Sprintf("%dx%d", cols, rows)
	return nil
}

func (f *fakeTerminal) Close() error {
	f.once.Do(func() { close(f.closed) })
	return f.PipeReader.Close()
}

func TestTerminal(t *testing.T) {
	ctx, term := testContext(t), newFakeTerminal()
	n := &fakeNode{terminal: term}
	conn := dial(t, ctx, n, "/api/containers/a1/terminal?shell=bash&cols=100&rows=30")

	if err := conn.Write(ctx, websocket.MessageBinary, []byte("ls\r")); err != nil {
		t.Fatal(err)
	}
	if _, out, err := conn.Read(ctx); err != nil || string(out) != "ls\r" {
		t.Fatalf("output = %q, %v; want the echo", out, err)
	}
	if got := strings.Join(n.calls, ";"); got != "exec a1 bash 100x30" {
		t.Errorf("node calls = %q", got)
	}

	// Resizes must reach the shell, not be typed into it.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"cols":120,"rows":40}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-term.sizes:
		if got != "120x40" {
			t.Errorf("resize = %s, want 120x40", got)
		}
	case <-ctx.Done():
		t.Fatal("resize never reached the shell")
	}

	// Typing exit ends the session normally, so the UI can say so.
	if err := conn.Write(ctx, websocket.MessageBinary, []byte("exit")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Errorf("after exit: %v, want a normal close", err)
	}
	waitDone(t, term.closed, "terminal not closed after the shell exited")
}

func TestTerminalNotRunning(t *testing.T) {
	ctx := testContext(t)
	n := &fakeNode{actionErr: fmt.Errorf("x: %w", node.ErrConflict)}
	_, _, err := dial(t, ctx, n, "/api/containers/a1/terminal?shell=sh").Read(ctx)
	var closed websocket.CloseError
	if !errors.As(err, &closed) || closed.Reason != "container is not running" {
		t.Errorf("close = %v, want a reason the user can act on", err)
	}
}

func TestStreamsLeakNoGoroutines(t *testing.T) {
	// Every opened drawer starts streams. If closing it left even one
	// goroutine behind, a long-running server would slowly fill up.
	ctx := testContext(t)
	open := func(path string) {
		n := newStreamNode()
		term := newFakeTerminal()
		n.terminal = term
		conn := dial(t, ctx, n, path)
		// Drop the connection without a close handshake, like a killed tab.
		if err := conn.CloseNow(); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(path, "terminal") {
			waitDone(t, term.closed, "terminal not closed after the browser left")
		} else {
			waitDone(t, n.streamDone, "stream not ended after the browser left")
		}
	}
	paths := []string{"/api/containers/a1/logs", "/api/containers/a1/stats", "/api/containers/a1/terminal?shell=sh"}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			settle := func(limit int) int {
				count := runtime.NumGoroutine()
				for i := 0; i < 100 && count > limit; i++ {
					time.Sleep(20 * time.Millisecond)
					count = runtime.NumGoroutine()
				}
				return count
			}
			time.Sleep(200 * time.Millisecond) // let earlier tests wind down
			before := runtime.NumGoroutine()
			const rounds = 20
			for range rounds {
				open(path)
			}
			// Each round leaves its idle test server and database (cleaned up
			// later), one goroutine each, so compare per round: a leak adds more.
			limit := before + 2*rounds
			if after := settle(limit); after > limit {
				t.Errorf("goroutines grew from %d to %d over %d streams", before, after, rounds)
			}
		})
	}
}
