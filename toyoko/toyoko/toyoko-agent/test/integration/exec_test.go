//go:build integration

// Package integration runs against the real Docker Engine:
//
//	go test -tags integration ./toyoko/toyoko-agent/test/integration
package integration

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"toyoko/toyoko/toyoko-agent/internal/node"
)

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestTerminalCloseLeavesNoProcesses(t *testing.T) {
	t.Parallel()
	// Docker keeps an exec'd shell alive after its connection closes. Without
	// our hang-up, each closed terminal would leak processes in the user's
	// container, including whatever was still running in the foreground.
	id := docker(t, "run", "-d", "redis:alpine")
	t.Cleanup(func() { docker(t, "rm", "-f", id) })
	d, err := node.NewDocker()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	for name, input := range map[string]string{"idle shell": "", "busy shell": "sleep 300\n"} {
		t.Run(name, func(t *testing.T) {
			term, err := d.Exec(context.Background(), id, "sh", 80, 24)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := term.Write([]byte(input)); err != nil {
				t.Fatal(err)
			}
			time.Sleep(500 * time.Millisecond)
			if top := docker(t, "top", id); !strings.Contains(top, "sh") {
				t.Fatalf("shell never started:\n%s", top)
			}
			if err := term.Close(); err != nil {
				t.Fatalf("close: %v", err)
			}
			deadline := time.Now().Add(5 * time.Second)
			for {
				top := docker(t, "top", id)
				// Only the header and redis itself may be left.
				if len(strings.Split(top, "\n")) == 2 {
					return
				}
				if time.Now().After(deadline) {
					t.Fatalf("processes left after close:\n%s", top)
				}
				time.Sleep(100 * time.Millisecond)
			}
		})
	}
}
