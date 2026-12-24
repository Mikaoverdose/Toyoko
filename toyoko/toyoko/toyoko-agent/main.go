// Command toyoko-agent runs on each machine and is the only part of Toyoko
// that touches Docker. It connects out to toyoko-server and answers its
// requests; it listens on no port.
package main

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"toyoko/internal/protocol"
	"toyoko/toyoko/toyoko-agent/internal/api"
	"toyoko/toyoko/toyoko-agent/internal/config"
	"toyoko/toyoko/toyoko-agent/internal/node"
	"toyoko/toyoko/toyoko-agent/internal/projects"
	"toyoko/toyoko/toyoko-agent/internal/store"
	"toyoko/toyoko/toyoko-agent/internal/updates"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("agent stopped", slog.Any("err", err))
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	docker, err := node.NewDocker()
	if err != nil {
		return err
	}
	defer docker.Close()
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
