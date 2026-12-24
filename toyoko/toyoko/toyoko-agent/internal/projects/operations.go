package projects

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"sync"
	"time"

	"toyoko/toyoko/toyoko-agent/internal/node"
	"toyoko/toyoko/toyoko-agent/internal/store"
)

func busy(op *liveOperation) error {
	return &Error{ErrConflict, fmt.Sprintf("another operation (%s) is still running on this app", op.op.Action)}
}

// start records an operation and runs its compose commands in the background,
// one operation at a time per project. The first command that fails ends it;
// after runs when all succeeded.
func (m *Manager) start(ctx context.Context, p store.Project, action string, commands [][]string, after func(context.Context) error) (store.Operation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx.Err() != nil {
		return store.Operation{}, &Error{ErrConflict, "Toyoko is shutting down"}
	}
	if m.running[p.Name] != nil {
		return store.Operation{}, busy(m.running[p.Name])
	}
	op, err := m.store.StartOperation(ctx, p.Name, action)
	if err != nil {
		return store.Operation{}, err
	}
	live := &liveOperation{op: op, changed: make(chan struct{})}
	m.running[p.Name] = live
	m.wg.Go(func() { m.run(p, live, commands, after) })
	return op, nil
}

func (m *Manager) run(p store.Project, live *liveOperation, commands [][]string, after func(context.Context) error) {
	ctx, cancel := context.WithTimeout(m.ctx, operationTimeout)
	defer cancel()
	op := live.op
	log := m.log.With(slog.String("app", p.Name), slog.String("action", op.Action), slog.Int64("operation", op.ID))
	log.Info("operation started")

	var err error
	for _, args := range commands {
		if err = m.node.Compose(ctx, node.ComposeProject{Name: p.Name, Dir: p.Dir, File: p.File}, live, args...); err != nil {
			break
		}
	}
	// From here on the result is recorded even while shutting down.
	record := context.WithoutCancel(ctx)
	if err == nil && after != nil {
		err = after(record)
	}
	op.Status = store.Succeeded
	if err != nil {
		op.Status = store.Failed
		fmt.Fprintf(live, "\n%s\n", failure(m.ctx, ctx, err))
		log.Warn("operation failed", slog.Any("err", err))
	} else {
		log.Info("operation succeeded")
	}
	op.FinishedAt = time.Now()
	if err := m.store.FinishOperation(record, op, live.output()); err != nil {
		log.Error("record operation", slog.Any("err", err))
	}
	m.mu.Lock()
	delete(m.running, p.Name)
	m.mu.Unlock()
	live.finish(op)
}

// failure explains why an operation failed, after compose's own output.
func failure(server, operation context.Context, err error) string {
	var exit *exec.ExitError
	switch {
	case server.Err() != nil:
		return "Stopped because Toyoko was shut down."
	case operation.Err() != nil:
		return fmt.Sprintf("Stopped because it took longer than %s.", operationTimeout)
	case errors.Is(err, exec.ErrNotFound):
		return "The docker command is not installed on this machine."
	case errors.As(err, &exit):
		return fmt.Sprintf("docker compose failed with exit code %d.", exit.ExitCode())
	default:
		return err.Error()
	}
}

// Running returns the operation running on each project.
func (m *Manager) Running() map[string]store.Operation {
	m.mu.Lock()
	defer m.mu.Unlock()
	ops := make(map[string]store.Operation, len(m.running))
	for name, live := range m.running {
		ops[name] = live.op
	}
	return ops
}

// Operations lists the newest operations, of one project or of all.
func (m *Manager) Operations(ctx context.Context, project string, limit int) ([]store.Operation, error) {
	return m.store.Operations(ctx, project, limit)
}

// Watch calls fn with an operation's output so far and then with each new
// part, and once more with its final state. It returns when the operation is
// over or ctx ends.
func (m *Manager) Watch(ctx context.Context, id int64, fn func(op store.Operation, output string) error) error {
	if live := m.live(id); live != nil {
		return live.watch(ctx, fn)
	}
	op, output, err := m.store.Operation(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return &Error{ErrNotFound, "operation not found"}
	}
	if err != nil {
		return err
	}
	return fn(op, output)
}

func (m *Manager) live(id int64) *liveOperation {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, live := range m.running {
		if live.op.ID == id {
			return live
		}
	}
	return nil
}

// maxOutput is how much output is kept. The end matters most: that is where
// errors are.
const maxOutput = 1 << 20

// liveOperation holds a running operation's output for everyone watching it.
type liveOperation struct {
	op store.Operation // as started; final has the result

	mu  sync.Mutex
	buf []byte
	// dropped counts bytes cut off the front of buf, so that watchers can
	// keep their position.
	dropped int
	final   *store.Operation
	changed chan struct{} // closed and replaced on every change
}

func (l *liveOperation) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	if len(l.buf) > maxOutput {
		// Cut at a line, and by a quarter so that this happens rarely.
		cut := len(l.buf) - maxOutput*3/4
		if i := bytes.IndexByte(l.buf[cut:], '\n'); i >= 0 {
			cut += i + 1
		}
		l.buf = append([]byte(nil), l.buf[cut:]...)
		l.dropped += cut
	}
	l.notify()
	return len(p), nil
}

func (l *liveOperation) finish(op store.Operation) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.final = &op
	l.notify()
}

func (l *liveOperation) notify() {
	close(l.changed)
	l.changed = make(chan struct{})
}

func (l *liveOperation) output() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return string(bytes.ToValidUTF8(l.buf, []byte("\uFFFD")))
}

func (l *liveOperation) watch(ctx context.Context, fn func(store.Operation, string) error) error {
	seen := 0
	for first := true; ; first = false {
		l.mu.Lock()
		unread := l.buf[max(seen-l.dropped, 0):]
		op, final, changed := l.op, l.final, l.changed
		if final != nil {
			op = *final
		} else {
			// Send whole lines, so no character is cut in half.
			unread = unread[:bytes.LastIndexByte(unread, '\n')+1]
		}
		seen = max(seen, l.dropped) + len(unread)
		output := string(unread)
		l.mu.Unlock()

		if first || output != "" || final != nil {
			if err := fn(op, output); err != nil {
				return err
			}
		}
		if final != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-changed:
		}
	}
}
