// Package config reads the server's settings from the environment.
package config

import (
	"os"
	"path/filepath"

	"toyoko/internal/datadir"
)

// Config holds the server's settings.
type Config struct {
	// Addr is where the HTTP server listens. It defaults to loopback because
	// it speaks plain HTTP; a reverse proxy adds TLS.
	Addr    string
	DataDir string
	// LocalTokenFile is where the agent on this machine finds its token.
	LocalTokenFile string
	// AgentImage is the image the UI's install command runs.
	AgentImage string
}

// Load reads the config from environment variables.
func Load() (Config, error) {
	dir, err := datadir.Open()
	if err != nil {
		return Config{}, err
	}
	return Config{
		Addr:           getenv("TOYOKO_ADDR", "127.0.0.1:8080"),
		DataDir:        dir,
		LocalTokenFile: getenv("TOYOKO_LOCAL_TOKEN_FILE", filepath.Join(dir, datadir.LocalToken)),
		AgentImage:     getenv("TOYOKO_AGENT_IMAGE", "ghcr.io/mikaoverdose/toyoko-agent:latest"),
	}, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
