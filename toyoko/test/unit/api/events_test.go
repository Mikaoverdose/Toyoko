package api_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"toyoko/internal/api"
	"toyoko/internal/node"
)

func newEventsNode() *fakeNode {
	return &fakeNode{events: make(chan node.Event), eventsDone: make(chan struct{})}
}

func dialEvents(t *testing.T, ctx context.Context, n *fakeNode) *websocket.Conn {
	t.Helper()
	return dial(t, ctx, n, "/api/events")
}

func dial(t *testing.T, ctx context.Context, n *fakeNode, path string) *websocket.Conn {
	t.Helper()
	srv := httptest.NewServer(newTestServer(t, n))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+path, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return conn
}

func waitDone(t *testing.T, done <-chan struct{}, why string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal(why)
	}
}

func TestEventsStream(t *testing.T) {
	// The UI refetches from these events instead of polling, so each Docker
	// change must arrive with the container and app it affects.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n := newEventsNode()
	conn := dialEvents(t, ctx, n)

	n.events <- node.Event{Type: "container", ID: "w1", Name: "shop-worker-1", Project: "shop", Action: "die", Time: 42}
	var got api.Event
	if err := wsjson.Read(ctx, conn, &got); err != nil {
		t.Fatalf("read: %v", err)
	}
	want := api.Event{Type: "container", ID: "w1", Name: "shop-worker-1", App: "shop", Action: "die", Time: 42}
	if got != want {
		t.Errorf("event = %+v, want %+v", got, want)
	}

	// Closing the drawer or page closes the socket; the Docker subscription
	// must end with it, or every visit leaks a goroutine and a stream.
	if err := conn.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Fatalf("close: %v", err)
	}
	waitDone(t, n.eventsDone, "Docker subscription still running after the socket closed")
}

func TestEventsDockerFailureClosesSocket(t *testing.T) {
	// If Docker's stream dies, the browser must see the socket close so it
	// can reconnect, rather than waiting forever on a silent socket.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n := newEventsNode()
	n.eventsErr = errors.New("docker gone")
	conn := dialEvents(t, ctx, n)

	close(n.events)
	_, _, err := conn.Read(ctx)
	if status := websocket.CloseStatus(err); status != websocket.StatusInternalError {
		t.Errorf("close status = %v (err %v), want StatusInternalError", status, err)
	}
	waitDone(t, n.eventsDone, "Events did not return")
}

func TestEventsCrossOriginRefused(t *testing.T) {
	// A WebSocket from another site's page could read this host's activity.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n := newEventsNode()
	srv := httptest.NewServer(newTestServer(t, n))
	defer srv.Close()
	_, res, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/events", &websocket.DialOptions{
		HTTPHeader: map[string][]string{"Origin": {"https://evil.example"}},
	})
	if err == nil || res == nil || res.StatusCode != 403 {
		t.Errorf("dial from other origin: err %v, response %v; want 403", err, res)
	}
}
