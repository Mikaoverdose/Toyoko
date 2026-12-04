package node

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"
)

// Event is a container change the UI should react to.
type Event struct {
	// Container is the container's ID.
	Container string
	// Project is the compose project, empty for standalone containers.
	Project string
	// Action is Docker's action, e.g. start, die, destroy or
	// "health_status: unhealthy".
	Action string
	// Time is when it happened, in Unix seconds.
	Time int64
}

// stateActions are the container events that change what the UI shows. Exec,
// attach, resize and similar events happen often and change nothing visible.
var stateActions = map[string]bool{
	"create": true, "start": true, "restart": true, "stop": true, "die": true,
	"kill": true, "oom": true, "pause": true, "unpause": true, "destroy": true,
	"rename": true,
}

// Events calls fn for each container state change until ctx ends, Docker
// fails, or fn returns an error. It returns nil when ctx ends.
func (d *Docker) Events(ctx context.Context, fn func(Event) error) error {
	res := d.client.Events(ctx, client.EventsListOptions{
		Filters: make(client.Filters).Add("type", string(events.ContainerEventType)),
	})
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-res.Err:
			if err == nil || errors.Is(err, context.Canceled) {
				return nil
			}
			return fmt.Errorf("docker events: %w", err)
		case m := <-res.Messages:
			action := string(m.Action)
			if !stateActions[action] && !strings.HasPrefix(action, "health_status") {
				continue
			}
			if err := fn(Event{
				Container: m.Actor.ID,
				Project:   m.Actor.Attributes[ProjectLabel],
				Action:    action,
				Time:      m.Time,
			}); err != nil {
				return err
			}
		}
	}
}
