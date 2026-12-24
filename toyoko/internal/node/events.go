package node

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"
)

// Event is a change the UI should react to.
type Event struct {
	// Type is what changed: container, image, volume or network.
	Type string
	// ID is the container's or network's ID, or the image's or volume's name.
	ID string
	// Name is what the user calls it, empty when Docker does not say.
	Name string
	// Project is the compose project, empty when it belongs to none.
	Project string
	// Action is Docker's action, e.g. start, die, destroy or
	// "health_status: unhealthy".
	Action string
	// Time is when it happened, in Unix seconds.
	Time int64
}

// visibleActions are the events that change what the UI shows. Exec, attach,
// mount and similar events happen often and change nothing visible.
var visibleActions = map[events.Type]map[string]bool{
	events.ContainerEventType: {
		"create": true, "start": true, "restart": true, "stop": true, "die": true,
		"kill": true, "oom": true, "pause": true, "unpause": true, "destroy": true,
		"rename": true,
	},
	events.ImageEventType:   {"pull": true, "tag": true, "untag": true, "delete": true, "import": true, "load": true},
	events.VolumeEventType:  {"create": true, "destroy": true},
	events.NetworkEventType: {"create": true, "destroy": true, "connect": true, "disconnect": true},
}

// Events calls fn for each visible change until ctx ends, Docker fails, or fn
// returns an error. It returns nil when ctx ends.
func (d *Docker) Events(ctx context.Context, fn func(Event) error) error {
	return d.events(ctx, client.EventsListOptions{}, fn)
}

func (d *Docker) events(ctx context.Context, opts client.EventsListOptions, fn func(Event) error) error {
	opts.Filters = make(client.Filters)
	for kind := range visibleActions {
		opts.Filters.Add("type", string(kind))
	}
	res := d.client.Events(ctx, opts)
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
			if !visibleActions[m.Type][action] && !strings.HasPrefix(action, "health_status") {
				continue
			}
			if err := fn(Event{
				Type:    string(m.Type),
				ID:      m.Actor.ID,
				Name:    m.Actor.Attributes["name"],
				Project: m.Actor.Attributes[ProjectLabel],
				Action:  action,
				Time:    m.Time,
			}); err != nil {
				return err
			}
		}
	}
}
