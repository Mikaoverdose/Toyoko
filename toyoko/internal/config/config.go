// Package config reads the server's settings from the environment.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Config holds the server's settings.
type Config struct {
	// Addr is where the HTTP server listens. It defaults to loopback because
	// the Docker socket is root-equivalent and there is no login yet.
	Addr string
	// DataDir holds the database and the compose projects made in the UI. It
	// is absolute, because compose and bind mounts need stable paths.
	DataDir string
	// UpdateInterval is how often registries are asked for newer images; 0
	// means never. Docker Hub limits how often anyone may ask.
	UpdateInterval time.Duration
}

// Load reads the config from environment variables.
func Load() (Config, error) {
	cfg := Config{Addr: getenv("TOYOKO_ADDR", "127.0.0.1:8080"), DataDir: os.Getenv("TOYOKO_DATA_DIR")}
	if cfg.DataDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return Config{}, fmt.Errorf("no default data directory, set TOYOKO_DATA_DIR: %w", err)
		}
		cfg.DataDir = filepath.Join(base, "toyoko")
	}
	var err error
	if cfg.DataDir, err = filepath.Abs(cfg.DataDir); err != nil {
		return Config{}, fmt.Errorf("data directory: %w", err)
	}
	if cfg.UpdateInterval, err = time.ParseDuration(getenv("TOYOKO_UPDATE_INTERVAL", "6h")); err != nil || cfg.UpdateInterval < 0 {
		return Config{}, fmt.Errorf("TOYOKO_UPDATE_INTERVAL must be a duration like 6h, or 0 to turn update checks off")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
