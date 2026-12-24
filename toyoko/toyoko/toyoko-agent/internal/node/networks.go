package node

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/moby/moby/client"
)

// Network is one Docker network.
type Network struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Driver string `json:"driver"`
	// Project is the compose project it belongs to, empty for others.
	Project string `json:"app"`
	// Internal networks have no way out to the internet.
	Internal bool     `json:"internal"`
	Subnets  []string `json:"subnets"`
	// Builtin networks come with Docker and can't be removed.
	Builtin bool `json:"builtin"`
	// Containers names the attached containers, running or not.
	Containers []string `json:"containers"`
}

// builtinNetworks are the ones Docker itself makes.
var builtinNetworks = map[string]bool{"bridge": true, "host": true, "none": true}

// Networks lists every network and the containers attached to it.
func (d *Docker) Networks(ctx context.Context) ([]Network, error) {
	res, err := d.client.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list networks: %w", err)
	}
	containers, err := d.client.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	attached := map[string][]string{}
	for _, c := range containers.Items {
		if c.NetworkSettings == nil {
			continue
		}
		for name := range c.NetworkSettings.Networks {
			attached[name] = append(attached[name], containerName(c.Names))
		}
	}
	networks := make([]Network, 0, len(res.Items))
	for _, n := range res.Items {
		item := Network{
			ID:         n.ID,
			Name:       n.Name,
			Driver:     n.Driver,
			Project:    n.Labels[ProjectLabel],
			Internal:   n.Internal,
			Subnets:    []string{},
			Builtin:    builtinNetworks[n.Name],
			Containers: sorted(attached[n.Name]),
		}
		for _, config := range n.IPAM.Config {
			if config.Subnet.IsValid() {
				item.Subnets = append(item.Subnets, config.Subnet.String())
			}
		}
		networks = append(networks, item)
	}
	slices.SortFunc(networks, func(a, b Network) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	return networks, nil
}

// CreateNetwork makes a bridge network. internal cuts it off from the
// internet.
func (d *Docker) CreateNetwork(ctx context.Context, name string, internal bool) error {
	_, err := d.client.NetworkCreate(ctx, name, client.NetworkCreateOptions{Driver: "bridge", Internal: internal})
	return resourceErr(err, "create network", name)
}

// RemoveNetwork deletes a network. It returns ErrConflict for a predefined
// network and while a running container is attached.
func (d *Docker) RemoveNetwork(ctx context.Context, id string) error {
	_, err := d.client.NetworkRemove(ctx, id, client.NetworkRemoveOptions{})
	return resourceErr(err, "remove network", id)
}
