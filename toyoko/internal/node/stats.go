package node

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// Stats is one sample of a container's resource use.
type Stats struct {
	Time time.Time
	// CPU is in percent of one core, so 200 means two full cores.
	CPU float64
	// Memory excludes the page cache, like `docker stats`. Both are bytes.
	Memory      uint64
	MemoryLimit uint64
	// NetworkRx and NetworkTx are bytes per second over all networks.
	NetworkRx float64
	NetworkTx float64
}

// Stats calls fn about once a second with the container's resource use, until
// ctx ends, Docker ends the stream, or fn returns an error. It returns nil
// when ctx or the stream ends.
func (d *Docker) Stats(ctx context.Context, id string, fn func(Stats) error) error {
	res, err := d.client.ContainerStats(ctx, id, client.ContainerStatsOptions{Stream: true})
	if err != nil {
		return containerErr(err, "read stats of", id)
	}
	defer res.Body.Close()

	dec := json.NewDecoder(res.Body)
	var prev container.StatsResponse
	for {
		var cur container.StatsResponse
		if err := dec.Decode(&cur); err != nil {
			if ctx.Err() != nil || errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("read stats of container %s: %w", id, err)
		}
		// CPU and network are rates, so they need two samples. Docker sends
		// samples with no read time for a container that is not running.
		if !prev.Read.IsZero() && cur.Read.After(prev.Read) {
			if err := fn(statsBetween(prev, cur)); err != nil {
				return err
			}
		}
		prev = cur
	}
}

func statsBetween(prev, cur container.StatsResponse) Stats {
	s := Stats{
		Time:        cur.Read,
		Memory:      memoryUsed(cur.MemoryStats),
		MemoryLimit: cur.MemoryStats.Limit,
	}
	cpu := delta(prev.CPUStats.CPUUsage.TotalUsage, cur.CPUStats.CPUUsage.TotalUsage)
	system := delta(prev.CPUStats.SystemUsage, cur.CPUStats.SystemUsage)
	if system > 0 {
		s.CPU = cpu / system * float64(cur.CPUStats.OnlineCPUs) * 100
	}
	seconds := cur.Read.Sub(prev.Read).Seconds()
	for name, network := range cur.Networks {
		// A network attached since the last sample has no rate yet.
		if before, ok := prev.Networks[name]; ok {
			s.NetworkRx += delta(before.RxBytes, network.RxBytes) / seconds
			s.NetworkTx += delta(before.TxBytes, network.TxBytes) / seconds
		}
	}
	return s
}

// delta is how much a counter grew, or 0 when it was reset by a restart.
func delta(before, after uint64) float64 {
	if after < before {
		return 0
	}
	return float64(after - before)
}

// memoryUsed subtracts the reclaimable page cache the way `docker stats`
// does. The key depends on the host's cgroup version.
func memoryUsed(m container.MemoryStats) uint64 {
	for _, key := range []string{"total_inactive_file", "inactive_file"} {
		if cache, ok := m.Stats[key]; ok && cache < m.Usage {
			return m.Usage - cache
		}
	}
	return m.Usage
}
