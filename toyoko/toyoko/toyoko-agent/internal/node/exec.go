package node

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/moby/moby/client"
)

// Terminal is a shell running in a container. Read returns its output and
// Write sends keystrokes. Close hangs up and unblocks both.
type Terminal interface {
	io.ReadWriteCloser
	Resize(ctx context.Context, cols, rows uint) error
}

// Docker leaves a shell running when its connection closes, so Close has to
// hang up itself. Every process started from a terminal inherits a marker in
// its environment, and hangUp sends SIGHUP to the processes that carry it.
const (
	sessionEnv    = "TOYOKO_TERMINAL"
	hangUp        = `for p in /proc/[0-9]*; do grep -qs "$1" "$p/environ" && kill -HUP "${p#/proc/}"; done`
	hangUpTimeout = 5 * time.Second
)

// Exec starts shell in a container with a terminal of the given size. The
// caller must Close it.
func (d *Docker) Exec(ctx context.Context, id, shell string, cols, rows uint) (Terminal, error) {
	session := sessionEnv + "=" + rand.Text()
	size := client.ConsoleSize{Height: rows, Width: cols}
	exec, err := d.client.ExecCreate(ctx, id, client.ExecCreateOptions{
		TTY:          true,
		ConsoleSize:  size,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Env:          []string{"TERM=xterm-256color", session},
		Cmd:          []string{shell},
	})
	if err != nil {
		return nil, containerErr(err, "open terminal in", id)
	}
	conn, err := d.client.ExecAttach(ctx, exec.ID, client.ExecAttachOptions{TTY: true, ConsoleSize: size})
	if err != nil {
		return nil, containerErr(err, "attach terminal in", id)
	}
	return &execTerminal{client: d.client, container: id, id: exec.ID, session: session, conn: conn.HijackedResponse}, nil
}

type execTerminal struct {
	client    *client.Client
	container string
	id        string
	session   string
	conn      client.HijackedResponse
}

func (t *execTerminal) Read(p []byte) (int, error)  { return t.conn.Reader.Read(p) }
func (t *execTerminal) Write(p []byte) (int, error) { return t.conn.Conn.Write(p) }

// Close ends the connection and hangs up on the shell if it still runs. It
// uses its own context because the caller's has usually ended by then.
func (t *execTerminal) Close() error {
	closeErr := t.conn.Conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), hangUpTimeout)
	defer cancel()
	return errors.Join(closeErr, t.hangUp(ctx))
}

func (t *execTerminal) hangUp(ctx context.Context) error {
	shell, err := t.client.ExecInspect(ctx, t.id, client.ExecInspectOptions{})
	if err != nil {
		return fmt.Errorf("inspect terminal: %w", err)
	}
	if !shell.Running {
		return nil
	}
	kill, err := t.client.ExecCreate(ctx, t.container, client.ExecCreateOptions{
		Cmd: []string{"sh", "-c", hangUp, "sh", t.session},
	})
	if err != nil {
		return fmt.Errorf("hang up terminal: %w", err)
	}
	if _, err := t.client.ExecStart(ctx, kill.ID, client.ExecStartOptions{Detach: true}); err != nil {
		return fmt.Errorf("hang up terminal: %w", err)
	}
	return nil
}

func (t *execTerminal) Resize(ctx context.Context, cols, rows uint) error {
	if _, err := t.client.ExecResize(ctx, t.id, client.ExecResizeOptions{Height: rows, Width: cols}); err != nil {
		return fmt.Errorf("resize terminal: %w", err)
	}
	return nil
}
