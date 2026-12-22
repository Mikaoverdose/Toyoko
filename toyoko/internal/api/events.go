package api

import (
	"context"
	"net/http"

	"toyoko/internal/node"
)

// Event is what the browser receives for each container change. The web
// uses it to refetch the affected queries instead of polling.
type Event struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	App    string `json:"app"`
	Action string `json:"action"`
	Time   int64  `json:"time"`
}

// events streams Docker container events over a WebSocket until the browser
// disconnects. Each socket has its own Docker subscription, so closing the
// socket ends it.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	s.stream(w, r, "events", func(ctx context.Context, send func(any) error) error {
		return s.node.Events(ctx, func(e node.Event) error {
			return send(Event{Type: "container", ID: e.Container, App: e.Project, Action: e.Action, Time: e.Time})
		})
	})
}
