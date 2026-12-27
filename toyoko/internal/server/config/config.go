// Package config reads the server's settings from the environment.
package config

import (
	"crypto/tls"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"toyoko/internal/datadir"
)

// Config holds the server's settings.
type Config struct {
	// Addr is where the HTTP server listens. It defaults to loopback because
	// it speaks plain HTTP; TLSAddr or a reverse proxy adds TLS.
	Addr string
	// TLSAddr is where it also listens for HTTPS, when there is a certificate.
	TLSAddr string
	DataDir string
	// LocalTokenFile is where the agent on this machine finds its token.
	LocalTokenFile string
	// AgentImage is the image the UI's install command runs.
	AgentImage string

	certFile string
	keyFile  string
}

// Load reads the config from environment variables.
func Load() (Config, error) {
	dir, err := datadir.Open()
	if err != nil {
		return Config{}, err
	}
	certFile, keyFile := os.Getenv("TOYOKO_TLS_CERT"), os.Getenv("TOYOKO_TLS_KEY")
	if (certFile == "") != (keyFile == "") {
		return Config{}, errors.New("HTTPS needs both TOYOKO_TLS_CERT and TOYOKO_TLS_KEY")
	}
	return Config{
		Addr:           getenv("TOYOKO_ADDR", "127.0.0.1:8080"),
		TLSAddr:        getenv("TOYOKO_TLS_ADDR", ":8443"),
		DataDir:        dir,
		LocalTokenFile: getenv("TOYOKO_LOCAL_TOKEN_FILE", filepath.Join(dir, datadir.LocalToken)),
		AgentImage:     getenv("TOYOKO_AGENT_IMAGE", "ghcr.io/mikaoverdose/toyoko-agent:latest"),
		certFile:       certFile,
		keyFile:        keyFile,
	}, nil
}

// TLS returns the settings for HTTPS, or nil when there is no certificate.
func (c Config) TLS() (*tls.Config, error) {
	if c.certFile == "" {
		return nil, nil
	}
	// Read for every connection, so a renewed certificate needs no restart.
	load := func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		cert, err := tls.LoadX509KeyPair(c.certFile, c.keyFile)
		if err != nil {
			return nil, fmt.Errorf("load the HTTPS certificate: %w", err)
		}
		return &cert, nil
	}
	if _, err := load(nil); err != nil {
		return nil, err
	}
	return &tls.Config{
		GetCertificate: load,
		// Go would add h2 itself, but not when the plain listener starts first.
		NextProtos: []string{"h2", "http/1.1"},
	}, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
