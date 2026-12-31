// Command toyoko-agent runs on each machine and is the only part of Toyoko
// that touches Docker. It connects out to toyoko-server and answers its
// requests; it listens on no port.
//
//	toyoko-agent               run the agent
//	toyoko-agent update <id>   replace the agent in that container by the
//	                           newest version; the agent starts this itself
package main

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"toyoko/internal/agent/api"
	"toyoko/internal/agent/config"
	"toyoko/internal/agent/node"
	"toyoko/internal/agent/projects"
	"toyoko/internal/agent/store"
	"toyoko/internal/agent/updates"
	"toyoko/internal/protocol"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log, os.Args[1:]); err != nil {
		log.Error("agent stopped", slog.Any("err", err))
		os.Exit(1)
	}
}

func run(log *slog.Logger, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(args) > 0 {
		if len(args) == 2 && args[0] == "update" {
			return update(ctx, args[1])
		}
		return fmt.Errorf("unknown arguments %q; the only command is update <container>", args)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	docker, err := node.NewDocker()
	if err != nil {
		return err
	}
	defer docker.Close()
	go docker.WatchImages(ctx, log)
	db, err := store.Open(ctx, filepath.Join(cfg.DataDir, "toyoko.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	manager, err := projects.New(ctx, db, docker, filepath.Join(cfg.DataDir, "projects"), log)
	if err != nil {
		return err
	}
	defer manager.Close()
	checker := updates.New(docker, log)
	if cfg.UpdateInterval > 0 {
		go checker.Run(ctx, cfg.UpdateInterval)
	}

	log.Info("agent started", slog.String("server", cfg.Server.Redacted()), slog.String("data", cfg.DataDir))
	stayConnected(ctx, cfg, api.New(docker, manager, checker, log).Handler(), log)
	log.Info("shutting down")
	return nil
}

// updateTimeout ends an update that hangs, so that another one can start.
const updateTimeout = 30 * time.Minute

func update(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()
	docker, err := node.NewDocker()
	if err != nil {
		return err
	}
	defer docker.Close()
	if err := docker.Update(ctx, id, os.Stdout); err != nil {
		return err
	}
	return docker.RemoveSelf(ctx)
}

const (
	minRetry = time.Second
	maxRetry = 30 * time.Second
)

// stayConnected reconnects until ctx ends. Compose operations belong to the
// agent, so they go on while the server is away.
func stayConnected(ctx context.Context, cfg config.Config, handler http.Handler, log *slog.Logger) {
	delay := minRetry
	for ctx.Err() == nil {
		token, err := cfg.Token()
		if err == nil {
			err = protocol.Connect(ctx, cfg.Server, token, handler, func() {
				log.Info("connected")
				delay = minRetry
			})
		}
		if ctx.Err() != nil {
			return
		}
		// Spread out, so that all agents don't rush a server that just started.
		wait := delay/2 + rand.N(delay/2)
		log.Warn("not connected", slog.Any("err", err), slog.Duration("retry", wait.Round(time.Millisecond)))
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		delay = min(delay*2, maxRetry)
	}
}
