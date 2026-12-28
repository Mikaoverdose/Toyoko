// Package node is the only part of Toyoko that talks to Docker. In
// single-machine mode the server uses a local Docker node directly; later the
// same interface is served by a remote agent.
package node

import (
	"context"
	"fmt"

	"github.com/moby/moby/client"
)

// Docker is a node backed by the local Docker Engine.
type Docker struct {
	client *client.Client
	images imageCache
}

// NewDocker connects to the Docker Engine configured by the environment
// (DOCKER_HOST etc.). Call Close when done.
func NewDocker() (*Docker, error) {
	c, err := client.New(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	return &Docker{client: c}, nil
}

// Close releases the Docker client.
func (d *Docker) Close() error {
	return d.client.Close()
}

// Ping checks that Docker answers and returns its API version.
func (d *Docker) Ping(ctx context.Context) (string, error) {
	ping, err := d.client.Ping(ctx, client.PingOptions{})
	if err != nil {
		return "", fmt.Errorf("ping docker: %w", err)
	}
	return ping.APIVersion, nil
}
