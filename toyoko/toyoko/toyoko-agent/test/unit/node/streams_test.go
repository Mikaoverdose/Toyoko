package node_test

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"toyoko/toyoko/toyoko-agent/internal/node"
)

// newDocker returns a node talking to a fake Docker daemon. routes maps the
// end of a request path, e.g. "/a1/logs", to its handler.
func newDocker(t *testing.T, routes map[string]http.HandlerFunc) *node.Docker {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_ping" {
			w.Header().Set("Api-Version", "1.51")
			return
		}
		for suffix, handler := range routes {
			if strings.HasSuffix(r.URL.Path, suffix) {
				handler(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"No such container"}`)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("DOCKER_HOST", "tcp://"+strings.TrimPrefix(srv.URL, "http://"))
	t.Setenv("DOCKER_TLS_VERIFY", "")
	d, err := node.NewDocker()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func inspect(tty bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"Id":"a1","Config":{"Tty":%t}}`, tty)
	}
}

// frame is one chunk of Docker's multiplexed log format: 1 is stdout, 2 is
// stderr.
func frame(stream byte, text string) string {
	header := make([]byte, 8)
	header[0] = stream
	binary.BigEndian.PutUint32(header[4:], uint32(len(text)))
	return string(header) + text
}

func write(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, body) }
}

func collectLogs(t *testing.T, d *node.Docker) []node.LogLine {
	t.Helper()
	var lines []node.LogLine
	err := d.Logs(context.Background(), "a1", 10, func(l node.LogLine) error {
		lines = append(lines, l)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

func line(stream, stamp, text string) node.LogLine {
	return node.LogLine{Stream: stream, Time: stamp, Text: text}
}

func TestLogs(t *testing.T) {
	const stamp = "2026-12-23T10:00:00.123456789Z"
	tests := []struct {
		name string
		tty  bool
		body string
		want []node.LogLine
	}{
		{
			// Without demuxing, the 8-byte headers would show up in the text.
			"streams are told apart", false,
			frame(1, stamp+" hello\n") + frame(2, stamp+" oops\n"),
			[]node.LogLine{line("stdout", stamp, "hello"), line("stderr", stamp, "oops")},
		},
		{
			"a line split over frames is one line", false,
			frame(1, stamp+" hel") + frame(1, "lo\n"),
			[]node.LogLine{line("stdout", stamp, "hello")},
		},
		{
			"a last line without newline is kept", false,
			frame(2, stamp+" panic: died"),
			[]node.LogLine{line("stderr", stamp, "panic: died")},
		},
		{
			// A TTY stream has no headers; demuxing it would fail.
			"tty output is raw", true,
			stamp + " \x1b[31mred\x1b[0m text\r\n",
			[]node.LogLine{line("stdout", stamp, "red text")},
		},
		{
			"empty lines and lines without a timestamp survive", true,
			stamp + " \nno stamp here\n",
			[]node.LogLine{line("stdout", stamp, ""), line("stdout", "", "no stamp here")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := collectLogs(t, newDocker(t, map[string]http.HandlerFunc{
				"/a1/json": inspect(tt.tty),
				"/a1/logs": write(tt.body),
			}))
			if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", tt.want) {
				t.Errorf("lines = %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestLogsEndWithContext(t *testing.T) {
	// Following logs has no natural end; closing the drawer must stop it.
	d := newDocker(t, map[string]http.HandlerFunc{
		"/a1/json": inspect(false),
		"/a1/logs": func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, frame(1, "2026-12-23T10:00:00Z hi\n"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- d.Logs(ctx, "a1", 10, func(node.LogLine) error { cancel(); return nil })
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("err = %v, want nil when the caller leaves", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("still following logs after the context ended")
	}
}

func TestMissingContainer(t *testing.T) {
	d := newDocker(t, nil)
	if err := d.Logs(context.Background(), "zz", 10, nil); !errors.Is(err, node.ErrNotFound) {
		t.Errorf("Logs = %v, want ErrNotFound", err)
	}
	if err := d.Stats(context.Background(), "zz", nil); !errors.Is(err, node.ErrNotFound) {
		t.Errorf("Stats = %v, want ErrNotFound", err)
	}
	if _, err := d.Exec(context.Background(), "zz", "sh", 80, 24); !errors.Is(err, node.ErrNotFound) {
		t.Errorf("Exec = %v, want ErrNotFound", err)
	}
}

func TestStats(t *testing.T) {
	// The numbers should match `docker stats`, which users compare with:
	// CPU relative to one core, and memory without the page cache.
	sample := func(second, cpu, system, rx int) string {
		return fmt.Sprintf(`{"read":"2026-12-23T10:00:%02dZ",
			"cpu_stats":{"cpu_usage":{"total_usage":%d},"system_cpu_usage":%d,"online_cpus":4},
			"memory_stats":{"usage":1000,"limit":5000,"stats":{"inactive_file":300}},
			"networks":{"eth0":{"rx_bytes":%d,"tx_bytes":50}}}`, second, cpu, system, rx)
	}
	const notRunning = `{"read":"0001-01-01T00:00:00Z"}`
	d := newDocker(t, map[string]http.HandlerFunc{"/a1/stats": write(
		notRunning + sample(1, 100, 1000, 0) + sample(3, 200, 1400, 2048) + sample(4, 10, 1800, 0),
	)})
	var got []node.Stats
	if err := d.Stats(context.Background(), "a1", func(s node.Stats) error {
		got = append(got, s)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d samples, want 2: the first has nothing to compare with", len(got))
	}
	// 100 of 400 CPU ticks on 4 cores is one full core; 2048 bytes over 2 s.
	if s := got[0]; s.CPU != 100 || s.Memory != 700 || s.MemoryLimit != 5000 || s.NetworkRx != 1024 || s.NetworkTx != 0 {
		t.Errorf("sample = %+v", s)
	}
	// Counters restart with the container; that must not look like a spike.
	if s := got[1]; s.CPU != 0 || s.NetworkRx != 0 {
		t.Errorf("after a counter reset = %+v, want zero rates", s)
	}
}
