package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"toyoko/internal/node"
	"toyoko/internal/projects"
)

const (
	writeTimeout = 5 * time.Second
	defaultTail  = 500
	maxTail      = 5000
	// maxTerminalInput allows large pastes; the library's default is 32 KiB.
	maxTerminalInput = 1 << 20
)

// LogLine is one container log line as the browser receives it.
type LogLine struct {
	Stream string `json:"stream"`
	Time   string `json:"time"`
	Text   string `json:"text"`
}

// Stats is one sample of a container's resource use as the browser receives
// it. Time is in Unix milliseconds, CPU in percent of one core, memory in
// bytes and network in bytes per second.
type Stats struct {
	Time        int64   `json:"time"`
	CPU         float64 `json:"cpu"`
	Memory      uint64  `json:"memory"`
	MemoryLimit uint64  `json:"memoryLimit"`
	NetworkRx   float64 `json:"networkRx"`
	NetworkTx   float64 `json:"networkTx"`
}

// stream upgrades to a WebSocket and sends run's messages as JSON until run
// returns or the browser disconnects, which cancels run's ctx.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, name string, run func(ctx context.Context, send func(any) error) error) {
	// Accept also refuses cross-origin upgrades (Origin host must match Host).
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.log.Warn(name+" websocket", slog.Any("err", err))
		return
	}
	// The browser sends nothing; CloseRead handles its close frame and cancels
	// ctx when it goes away.
	ctx := conn.CloseRead(r.Context())
	err = run(ctx, func(message any) error {
		wctx, cancel := context.WithTimeout(ctx, writeTimeout)
		defer cancel()
		return wsjson.Write(wctx, conn, message)
	})
	if ctx.Err() != nil {
		err = nil
	}
	s.closeStream(conn, name, err)
}

// streamError is a message for the user about why a stream ended.
type streamError string

func (e streamError) Error() string { return string(e) }

// closeStream ends a socket. The browser can't see an HTTP status once the
// socket is open, so the close reason carries a safe message instead.
func (s *Server) closeStream(conn *websocket.Conn, name string, err error) {
	code, reason := websocket.StatusInternalError, "docker request failed"
	var problem *projects.Error
	var message streamError
	switch {
	case err == nil:
		code, reason = websocket.StatusNormalClosure, ""
	case errors.As(err, &message):
		reason = string(message)
	case errors.Is(err, node.ErrNotFound):
		reason = "container not found"
	case errors.Is(err, node.ErrConflict):
		reason = "container is not running"
	case errors.As(err, &problem):
		reason = problem.Message
	default:
		s.log.Error(name+" stream", slog.Any("err", err))
	}
	// Close errors only mean the browser is already gone, so they are ignored.
	_ = conn.Close(code, reason)
}

// containerLogs streams the last ?tail= lines and then new ones.
func (s *Server) containerLogs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "container not found")
		return
	}
	tail, ok := queryUint(r, "tail", defaultTail, maxTail)
	if !ok {
		writeError(w, http.StatusBadRequest, "tail must be between 1 and "+strconv.Itoa(maxTail))
		return
	}
	s.stream(w, r, "logs", func(ctx context.Context, send func(any) error) error {
		return s.node.Logs(ctx, id, int(tail), func(l node.LogLine) error {
			return send(LogLine{Stream: l.Stream, Time: l.Time, Text: l.Text})
		})
	})
}

func (s *Server) containerStats(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "container not found")
		return
	}
	s.stream(w, r, "stats", func(ctx context.Context, send func(any) error) error {
		return s.node.Stats(ctx, id, func(st node.Stats) error {
			return send(Stats{
				Time:        st.Time.UnixMilli(),
				CPU:         st.CPU,
				Memory:      st.Memory,
				MemoryLimit: st.MemoryLimit,
				NetworkRx:   st.NetworkRx,
				NetworkTx:   st.NetworkTx,
			})
		})
	})
}

// terminalShells are the only commands the terminal starts.
var terminalShells = map[string]bool{"sh": true, "bash": true}

const maxTerminalSize = 1000

// terminalSize is the text message the browser sends when it resizes.
type terminalSize struct {
	Cols uint `json:"cols"`
	Rows uint `json:"rows"`
}

// containerTerminal runs ?shell= in a container. Binary messages carry
// keystrokes in and output out; text messages from the browser are resizes.
func (s *Server) containerTerminal(w http.ResponseWriter, r *http.Request) {
	id, shell := r.PathValue("id"), r.URL.Query().Get("shell")
	if !validID.MatchString(id) {
		writeError(w, http.StatusNotFound, "container not found")
		return
	}
	cols, colsOK := queryUint(r, "cols", 80, maxTerminalSize)
	rows, rowsOK := queryUint(r, "rows", 24, maxTerminalSize)
	if !terminalShells[shell] || !colsOK || !rowsOK {
		writeError(w, http.StatusBadRequest, "invalid shell or terminal size")
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.log.Warn("terminal websocket", slog.Any("err", err))
		return
	}
	conn.SetReadLimit(maxTerminalInput)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	term, err := s.node.Exec(ctx, id, shell, cols, rows)
	if err != nil {
		s.closeStream(conn, "terminal", err)
		return
	}
	s.log.Info("terminal opened", slog.String("container", id), slog.String("shell", shell))

	// Keystrokes are copied by a second goroutine. It ends when the socket
	// closes, and closing the terminal then ends the output loop below.
	inputDone := make(chan struct{})
	go func() {
		defer close(inputDone)
		s.terminalInput(ctx, conn, term)
		if err := term.Close(); err != nil {
			s.log.Warn("close terminal", slog.String("container", id), slog.Any("err", err))
		}
	}()
	s.closeStream(conn, "terminal", terminalOutput(ctx, conn, term))
	<-inputDone
	s.log.Info("terminal closed", slog.String("container", id))
}

// terminalInput copies keystrokes and resizes to the shell until either side
// goes away.
func (s *Server) terminalInput(ctx context.Context, conn *websocket.Conn, term node.Terminal) {
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if kind == websocket.MessageBinary {
			if _, err := term.Write(data); err != nil {
				return
			}
			continue
		}
		var size terminalSize
		if err := json.Unmarshal(data, &size); err != nil || size.Cols == 0 || size.Rows == 0 || size.Cols > maxTerminalSize || size.Rows > maxTerminalSize {
			continue
		}
		if err := term.Resize(ctx, size.Cols, size.Rows); err != nil {
			// The shell may have just exited; the output loop notices that.
			s.log.Warn("terminal", slog.Any("err", err))
		}
	}
}

// terminalOutput copies the shell's output to the browser until the shell
// exits or the browser goes away; both are normal ends.
func terminalOutput(ctx context.Context, conn *websocket.Conn, term node.Terminal) error {
	buf := make([]byte, 32<<10)
	for {
		n, err := term.Read(buf)
		if n > 0 {
			wctx, cancel := context.WithTimeout(ctx, writeTimeout)
			werr := conn.Write(wctx, websocket.MessageBinary, buf[:n])
			cancel()
			if werr != nil {
				return nil
			}
		}
		if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// queryUint reads a query parameter from 1 to limit, or fallback if absent.
func queryUint(r *http.Request, key string, fallback, limit uint) (uint, bool) {
	v := r.URL.Query().Get(key)
	if v == "" {
		return fallback, true
	}
	n, err := strconv.ParseUint(v, 10, 32)
	return uint(n), err == nil && n >= 1 && uint(n) <= limit
}
