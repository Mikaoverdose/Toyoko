package api_test

import (
	"fmt"
	"slices"
	"testing"

	"toyoko/internal/agent/node"
)

const agentImage = "ghcr.io/mikaoverdose/toyoko-agent:latest"

func newToyokoNode() *fakeNode {
	return &fakeNode{
		own:    node.Toyoko{Containers: []node.Container{{ID: "a1", Image: agentImage, ImageID: "old"}}, Server: true},
		images: []node.Image{{ID: "old", Tags: []string{agentImage}, Digests: []string{"ghcr.io/mikaoverdose/toyoko-agent@sha256:old"}}},
	}
}

func TestToyokoStatus(t *testing.T) {
	failed := node.Updater{Failed: true, Output: "no space left on device"}
	tests := []struct {
		name string
		// digest is what the registry answers; "" is no check at all.
		digest  string
		updater node.Updater
		want    string
		output  string
	}{
		// Before a registry answered, "up to date" would be a guess.
		{"not checked", "", node.Updater{}, "unknown", ""},
		{"same version", "sha256:old", node.Updater{}, "current", ""},
		{"newer version", "sha256:new", node.Updater{}, "outdated", ""},
		{"update runs", "sha256:new", node.Updater{Running: true}, "updating", ""},
		{"update failed", "sha256:new", failed, "failed", failed.Output},
		// A restarted agent has not checked yet. "unknown" would hide the failure.
		{"failed, not checked", "", failed, "failed", failed.Output},
		// Someone updated by hand since; the old failure must not stay forever.
		{"failed, then updated", "sha256:old", failed, "current", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := newToyokoNode()
			n.updater, n.digest = tt.updater, tt.digest
			h := newTestServer(t, n)
			if tt.digest != "" {
				if code, body := sendJSON(t, h, "POST", "/api/toyoko/check", nil); code != 200 || body["state"] != tt.want {
					t.Errorf("check = %d %v, want state %s", code, body, tt.want)
				}
			}
			code, body := get(t, h, "/api/toyoko")
			if code != 200 || body["state"] != tt.want || body["output"] != tt.output || body["server"] != true {
				t.Errorf("status = %d %v, want state %s with output %q", code, body, tt.want, tt.output)
			}
		})
	}
}

// Someone who asks and gets no answer must not read "up to date".
func TestToyokoCheckWithoutAnswer(t *testing.T) {
	code, body := sendJSON(t, newTestServer(t, newToyokoNode()), "POST", "/api/toyoko/check", nil)
	if code != 502 || body["error"] != "the image registry gave no answer, see the agent's log" {
		t.Errorf("check = %d %v, want 502 without the registry's own words", code, body)
	}
}

func TestUpdateToyoko(t *testing.T) {
	n := newToyokoNode()
	if code, body := sendJSON(t, newTestServer(t, n), "POST", "/api/toyoko/update", nil); code != 202 || body["state"] != "updating" {
		t.Errorf("update = %d %v, want 202 and updating", code, body)
	}
	if !slices.Equal(n.calls, []string{"update toyoko"}) {
		t.Errorf("calls = %v", n.calls)
	}

	for _, tt := range []struct {
		name string
		err  error
		code int
		want string
	}{
		{"already running", fmt.Errorf("remove: %w: container is running", node.ErrConflict), 409, "an update is already running"},
		{"not in a container", node.ErrNoContainer, 409, node.ErrNoContainer.Error()},
		{"compose file gone", fmt.Errorf("%w: bind source path does not exist: /root/x", node.ErrComposeFiles), 409, node.ErrComposeFiles.Error()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n := newToyokoNode()
			n.actionErr = tt.err
			if code, body := sendJSON(t, newTestServer(t, n), "POST", "/api/toyoko/update", nil); code != tt.code || body["error"] != tt.want {
				t.Errorf("update = %d %v, want %d %q", code, body, tt.code, tt.want)
			}
		})
	}
}

// The update stops the agent, and with it the deploys it runs.
func TestUpdateToyokoWaitsForDeploys(t *testing.T) {
	n := newToyokoNode()
	n.deploying = make(chan struct{})
	h := newTestServer(t, n)
	defer close(n.deploying)
	sendJSON(t, h, "POST", "/api/apps", map[string]string{"name": "blog", "compose": composeYAML})
	if code, body := sendJSON(t, h, "POST", "/api/apps/blog/up", nil); code != 202 {
		t.Fatalf("up = %d %v", code, body)
	}
	if code, _ := sendJSON(t, h, "POST", "/api/toyoko/update", nil); code != 409 || len(n.calls) != 0 {
		t.Errorf("update during a deploy = %d, calls %v; want 409 and nothing started", code, n.calls)
	}
}
