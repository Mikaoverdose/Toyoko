// Package config reads the server's settings from the environment.
package config

import "os"

// Config holds the server's settings.
type Config struct {
	// Addr is where the HTTP server listens. It defaults to loopback because
	// the Docker socket is root-equivalent and there is no login yet.
	Addr string
}

// Load reads the config from environment variables.
func Load() Config {
	return Config{Addr: getenv("TOYOKO_ADDR", "127.0.0.1:8080")}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
