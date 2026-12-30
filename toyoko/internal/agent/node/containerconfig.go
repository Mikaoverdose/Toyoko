package node

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

// ContainerConfig is how a container was set up.
type ContainerConfig struct {
	// Command is the entrypoint and its arguments.
	Command []string
	// Restart is the restart policy as in a compose file, e.g. "no" or
	// "on-failure:3".
	Restart string
	// Memory is the limit in bytes, 0 when there is none.
	Memory int64
	// CPUs is the limit in cores, 0 when there is none.
	CPUs   float64
	Ports  []Port
	Mounts []Mount
	// Env often holds secrets.
	Env []EnvVar
}

// Mount is a volume or a host path inside a container.
type Mount struct {
	// Type is Docker's type, e.g. bind, volume or tmpfs.
	Type string
	// Source is the volume's name or the path on the host, empty for tmpfs.
	Source   string
	Target   string
	ReadOnly bool
}

// EnvVar is one environment variable.
type EnvVar struct {
	Name  string
	Value string
}

// ContainerConfig returns how a container was set up, by ID or name.
func (d *Docker) ContainerConfig(ctx context.Context, id string) (ContainerConfig, error) {
	c, err := d.inspect(ctx, id)
	if err != nil {
		return ContainerConfig{}, err
	}
	return config(c), nil
}

func config(c container.InspectResponse) ContainerConfig {
	out := ContainerConfig{Restart: string(container.RestartPolicyDisabled)}
	if c.Path != "" {
		out.Command = append([]string{c.Path}, c.Args...)
	}
	if c.Config != nil {
		for _, env := range c.Config.Env {
			name, value, _ := strings.Cut(env, "=")
			out.Env = append(out.Env, EnvVar{Name: name, Value: value})
		}
		slices.SortFunc(out.Env, func(a, b EnvVar) int { return cmp.Compare(a.Name, b.Name) })
	}
	// These have the ports Docker picked itself, but only while it runs.
	if c.NetworkSettings != nil {
		out.Ports = ports(c.NetworkSettings.Ports)
	}
	if h := c.HostConfig; h != nil {
		if len(out.Ports) == 0 {
			out.Ports = ports(h.PortBindings)
		}
		if !h.RestartPolicy.IsNone() {
			out.Restart = string(h.RestartPolicy.Name)
		}
		if h.RestartPolicy.MaximumRetryCount > 0 {
			out.Restart += fmt.Sprintf(":%d", h.RestartPolicy.MaximumRetryCount)
		}
		out.Memory = h.Memory
		out.CPUs = cpuLimit(h.Resources)
	}
	for _, m := range c.Mounts {
		mount := Mount{Type: string(m.Type), Source: m.Source, Target: m.Destination, ReadOnly: !m.RW}
		if m.Name != "" {
			mount.Source = m.Name
		}
		out.Mounts = append(out.Mounts, mount)
	}
	slices.SortFunc(out.Mounts, func(a, b Mount) int { return cmp.Compare(a.Target, b.Target) })
	return out
}

// cpuLimit reads both ways to limit CPU: --cpus, and the older quota per
// period, whose period is 100 ms unless set.
func cpuLimit(r container.Resources) float64 {
	if r.NanoCPUs > 0 {
		return float64(r.NanoCPUs) / 1e9
	}
	if r.CPUQuota <= 0 {
		return 0
	}
	period := r.CPUPeriod
	if period == 0 {
		period = 100_000
	}
	return float64(r.CPUQuota) / float64(period)
}

func ports(bindings network.PortMap) []Port {
	var out []Port
	for port, hosts := range bindings {
		exposed := Port{Private: port.Num(), Type: string(port.Proto())}
		if len(hosts) == 0 {
			out = append(out, exposed)
		}
		for _, host := range hosts {
			published := exposed
			if host.HostIP.IsValid() {
				published.IP = host.HostIP.String()
			}
			// Empty when Docker picks a port at the next start.
			if public, err := strconv.ParseUint(host.HostPort, 10, 16); err == nil {
				published.Public = uint16(public)
			}
			out = append(out, published)
		}
	}
	slices.SortFunc(out, func(a, b Port) int {
		return cmp.Or(cmp.Compare(a.Private, b.Private), cmp.Compare(a.Type, b.Type), cmp.Compare(a.IP, b.IP), cmp.Compare(a.Public, b.Public))
	})
	return out
}
