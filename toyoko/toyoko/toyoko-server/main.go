// Command toyoko-server serves the web UI and passes its requests on to the
// agents. It never touches Docker itself.
//
//	toyoko-server                  run the server
//	toyoko-server reset-password   make up a new password, after losing it
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"toyoko/toyoko/toyoko-server/internal/api"
	"toyoko/toyoko/toyoko-server/internal/auth"
	"toyoko/toyoko/toyoko-server/internal/config"
	"toyoko/toyoko/toyoko-server/internal/hosts"
	"toyoko/toyoko/toyoko-server/internal/store"
	"toyoko/toyoko/toyoko-server/internal/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log, os.Args[1:]); err != nil {
		log.Error("server stopped", slog.Any("err", err))
		os.Exit(1)
	}
}

func run(log *slog.Logger, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, filepath.Join(cfg.DataDir, "server.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	login, err := auth.New(ctx, db, cfg.DataDir, log)
	if err != nil {
		return err
	}
	if len(args) > 0 {
		if len(args) == 1 && args[0] == "reset-password" {
			return login.Reset(ctx)
		}
		return fmt.Errorf("unknown arguments %q; the only command is reset-password", args)
	}
	registry := hosts.New(db, log)
	defer registry.Close()
	if err := registry.AddLocal(ctx, cfg.LocalTokenFile); err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(login, registry, cfg.AgentImage, log).Handler(web.Handler()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// No WriteTimeout: prune and disk usage can take minutes.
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
