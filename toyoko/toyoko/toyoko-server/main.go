package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"toyoko/internal/api"
	"toyoko/internal/config"
	"toyoko/internal/node"
	"toyoko/internal/projects"
	"toyoko/internal/store"
	"toyoko/internal/updates"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", slog.Any("err", err))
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

	// Compose files and .env files hold secrets, so only this user may look.
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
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

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(docker, manager, checker, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// No WriteTimeout: later routes stream logs and events.
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info("listening", slog.String("addr", cfg.Addr), slog.String("data", cfg.DataDir))
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
