package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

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

const eventWriteTimeout = 5 * time.Second

// events streams Docker container events over a WebSocket until the browser
// disconnects. Each socket has its own Docker subscription, so closing the
// socket ends it.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	// Accept also refuses cross-origin upgrades (Origin host must match Host).
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.log.Warn("events websocket", slog.Any("err", err))
		return
	}
	// The browser sends nothing; CloseRead handles its close frame and cancels
	// ctx when it goes away.
	ctx := conn.CloseRead(r.Context())

	err = s.node.Events(ctx, func(e node.Event) error {
		wctx, cancel := context.WithTimeout(ctx, eventWriteTimeout)
		defer cancel()
		return wsjson.Write(wctx, conn, Event{Type: "container", ID: e.Container, App: e.Project, Action: e.Action, Time: e.Time})
	})
	// Close errors only mean the browser is already gone, so they are ignored.
	if err != nil && ctx.Err() == nil {
		s.log.Error("events stream", slog.Any("err", err))
		_ = conn.Close(websocket.StatusInternalError, "event stream failed")
		return
	}
	_ = conn.Close(websocket.StatusNormalClosure, "")
}
