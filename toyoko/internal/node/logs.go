package node

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
)

// LogLine is one line a container wrote.
type LogLine struct {
	// Stream is stdout or stderr. Containers with a TTY only have stdout.
	Stream string
	// Time is Docker's RFC 3339 timestamp, empty when it sent none.
	Time string
	// Text is the line without its newline and terminal color codes.
	Text string
}

// maxLogLine caps how much of an unfinished line is held in memory.
const maxLogLine = 64 << 10

// ansiCodes matches terminal escape sequences (colors, cursor moves, titles),
// which would show up as garbage in the browser.
var ansiCodes = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_])`)

// Logs calls fn for the container's last tail lines and then for each new
// line, until ctx ends, the container stops, or fn returns an error. It
// returns nil when ctx ends or the container stops.
func (d *Docker) Logs(ctx context.Context, id string, tail int, fn func(LogLine) error) error {
	info, err := d.client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return containerErr(err, "inspect", id)
	}
	logs, err := d.client.ContainerLogs(ctx, id, client.ContainerLogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Timestamps: true,
		Follow:     true,
		Tail:       strconv.Itoa(tail),
	})
	if err != nil {
		return containerErr(err, "read logs of", id)
	}
	defer logs.Close()

	stdout := &lineWriter{stream: "stdout", fn: fn}
	stderr := &lineWriter{stream: "stderr", fn: fn}
	if info.Container.Config != nil && info.Container.Config.Tty {
		// A TTY has one raw stream; anything else is multiplexed.
		_, err = io.Copy(stdout, logs)
	} else {
		_, err = stdcopy.StdCopy(stdout, stderr, logs)
	}
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read logs of container %s: %w", id, err)
	}
	if err := stdout.flush(); err != nil {
		return err
	}
	return stderr.flush()
}

// lineWriter splits what is written to it into lines and passes them to fn.
type lineWriter struct {
	stream string
	fn     func(LogLine) error
	buf    []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		line, rest, found := bytes.Cut(w.buf, []byte("\n"))
		if !found {
			break
		}
		w.buf = rest
		if err := w.fn(parseLogLine(w.stream, line)); err != nil {
			return 0, err
		}
	}
	if len(w.buf) > maxLogLine {
		if err := w.flush(); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// flush passes on a last line that has no newline.
func (w *lineWriter) flush() error {
	if len(w.buf) == 0 {
		return nil
	}
	line := w.buf
	w.buf = nil
	return w.fn(parseLogLine(w.stream, line))
}

func parseLogLine(stream string, raw []byte) LogLine {
	line := LogLine{Stream: stream}
	if stamp, rest, found := bytes.Cut(raw, []byte(" ")); found {
		if _, err := time.Parse(time.RFC3339Nano, string(stamp)); err == nil {
			line.Time = string(stamp)
			raw = rest
		}
	}
	line.Text = string(ansiCodes.ReplaceAll(bytes.TrimSuffix(raw, []byte("\r")), nil))
	return line
}
