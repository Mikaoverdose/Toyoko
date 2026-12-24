// Package config reads the agent's settings from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"toyoko/internal/datadir"
)

// Config holds the agent's settings.
type Config struct {
	// Server is the Toyoko server to connect to.
	Server *url.URL
	// DataDir holds the database and the compose projects made in the UI.
	DataDir string
	// UpdateInterval is how often registries are asked for newer images; 0
	// means never. Docker Hub limits how often anyone may ask.
	UpdateInterval time.Duration

	token     string
	tokenFile string
}

// Load reads the config from environment variables.
func Load() (Config, error) {
	dir, err := datadir.Open()
	if err != nil {
		return Config{}, err
	}
	cfg := Config{DataDir: dir, token: os.Getenv("TOYOKO_TOKEN"), tokenFile: getenv("TOYOKO_TOKEN_FILE", filepath.Join(dir, datadir.LocalToken))}
	if cfg.Server, err = serverURL(getenv("TOYOKO_SERVER", "http://127.0.0.1:8080"), os.Getenv("TOYOKO_ALLOW_HTTP") == "true"); err != nil {
		return Config{}, err
	}
	if cfg.UpdateInterval, err = time.ParseDuration(getenv("TOYOKO_UPDATE_INTERVAL", "6h")); err != nil || cfg.UpdateInterval < 0 {
		return Config{}, errors.New("TOYOKO_UPDATE_INTERVAL must be a duration like 6h, or 0 to turn update checks off")
	}
	return cfg, nil
}

// serverURL refuses to send the token over a network unencrypted: whoever
// controls the server's end of this connection controls this machine.
func serverURL(raw string, allowHTTP bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("TOYOKO_SERVER must be a URL like https://toyoko.example.com, not %q", raw)
	}
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme == "http" && !local && !allowHTTP {
		return nil, errors.New("TOYOKO_SERVER must use https; set TOYOKO_ALLOW_HTTP=true only for a private network you trust")
	}
	return u, nil
}

// Token returns the agent's token. It is read for every connection, because
// the server may write or replace the file while the agent runs.
func (c Config) Token() (string, error) {
	if c.token != "" {
		return c.token, nil
	}
	data, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return "", fmt.Errorf("no token yet, set TOYOKO_TOKEN or start the server on this machine: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
