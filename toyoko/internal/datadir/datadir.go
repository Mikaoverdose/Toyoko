// Package datadir finds the folder Toyoko keeps its data in.
package datadir

import (
	"fmt"
	"os"
	"path/filepath"
)

// LocalToken is the file, in a data directory, through which a server hands
// the agent on the same machine its token.
const LocalToken = "local-agent-token"

// Open returns TOYOKO_DATA_DIR, or toyoko in the user's config directory, as
// an absolute path, and makes sure it exists.
func Open() (string, error) {
	dir := os.Getenv("TOYOKO_DATA_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("no default data directory, set TOYOKO_DATA_DIR: %w", err)
		}
		dir = filepath.Join(base, "toyoko")
	}
	// Compose and bind mounts need stable paths.
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("data directory: %w", err)
	}
	// It holds passwords and tokens, so only this user may look.
	return dir, os.MkdirAll(dir, 0o700)
}
