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
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"toyoko/internal/server/api"
	"toyoko/internal/server/auth"
	"toyoko/internal/server/config"
	"toyoko/internal/server/hosts"
	"toyoko/internal/server/store"
	"toyoko/internal/server/web"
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
	tlsConfig, err := cfg.TLS()
	if err != nil {
		return err
	}
	registry := hosts.New(db, log)
	defer registry.Close()
	if err := registry.AddLocal(ctx, cfg.LocalTokenFile); err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(login, registry, cfg.AgentImage, log).Handler(web.Handler(web.Files())),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// No WriteTimeout: prune and disk usage can take minutes.
		TLSConfig: tlsConfig,
	}

	listeners := 1
	serveErr := make(chan error, 2)
	if tlsConfig != nil {
		// Next to plain HTTP, not instead of it: the agent on this machine
		// connects by a name that no certificate covers.
		ln, err := net.Listen("tcp", cfg.TLSAddr)
		if err != nil {
			return err
		}
		listeners++
		go func() {
			log.Info("listening for https", slog.String("addr", cfg.TLSAddr))
			serveErr <- srv.ServeTLS(ln, "", "")
		}()
	}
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
	for range listeners {
		if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	return nil
}
