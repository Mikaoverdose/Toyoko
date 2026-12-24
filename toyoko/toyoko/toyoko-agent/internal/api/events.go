package api

import (
	"context"
	"net/http"
	"time"

	"toyoko/toyoko/toyoko-agent/internal/node"
)

// Event is what the browser receives for each change in Docker. The web uses
// it to refetch the affected queries instead of polling.
type Event struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	App    string `json:"app"`
	Action string `json:"action"`
	Time   int64  `json:"time"`
}

// events streams Docker events over a WebSocket until the browser
// disconnects. Each socket has its own Docker subscription, so closing the
// socket ends it.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	s.stream(w, r, "events", func(ctx context.Context, send func(any) error) error {
		return s.node.Events(ctx, func(e node.Event) error {
			return send(newEvent(e))
		})
	})
}

func newEvent(e node.Event) Event {
	return Event{Type: e.Type, ID: e.ID, Name: e.Name, App: e.Project, Action: e.Action, Time: e.Time}
}

const (
	recentEvents = 24 * time.Hour
	recentLimit  = 20
)

// recentEvents returns what happened lately, newest first.
func (s *Server) recentEvents(w http.ResponseWriter, r *http.Request) {
	events, err := s.node.RecentEvents(r.Context(), time.Now().Add(-recentEvents), recentLimit)
	if err != nil {
		s.dockerError(w, "recent events", err)
		return
	}
	out := make([]Event, 0, len(events))
	for _, e := range events {
		out = append(out, newEvent(e))
	}
	writeJSON(w, http.StatusOK, out)
}
