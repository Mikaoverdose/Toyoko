package projects

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/compose-spec/compose-go/v2/dotenv"
	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
)

const (
	composeFile = "compose.yaml"
	envFile     = ".env"
)

// Files is what the compose editor edits.
type Files struct {
	Compose string
	Env     string
	// Version identifies this content, so saving can notice that a file
	// changed on disk in the meantime.
	Version string
}

func newFiles(compose, env string) Files {
	sum := sha256.Sum256([]byte(compose + "\x00" + env))
	return Files{Compose: compose, Env: env, Version: hex.EncodeToString(sum[:8])}
}

// readFiles reads a project's compose file and its .env, which may not exist.
func readFiles(dir, file string) (Files, error) {
	compose, err := os.ReadFile(file)
	if err != nil {
		return Files{}, err
	}
	env, err := os.ReadFile(filepath.Join(dir, envFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Files{}, err
	}
	return newFiles(string(compose), string(env)), nil
}

// writeFiles saves in place, which keeps an adopted file's mode and symlink.
// New files are private because they often hold passwords.
func writeFiles(dir, file, compose, env string) error {
	if err := os.WriteFile(file, []byte(compose), 0o600); err != nil {
		return err
	}
	path := filepath.Join(dir, envFile)
	if _, err := os.Stat(path); env == "" && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return os.WriteFile(path, []byte(env), 0o600)
}

// validate checks a compose file the way `docker compose` would load it.
func validate(ctx context.Context, name, dir, file, compose, env string) error {
	vars, err := dotenv.Parse(strings.NewReader(env))
	if err != nil {
		return &Error{ErrInvalid, fmt.Sprintf(".env is not valid: %v", err)}
	}
	project, err := loader.LoadWithContext(ctx, types.ConfigDetails{
		WorkingDir:  dir,
		ConfigFiles: []types.ConfigFile{{Filename: file, Content: []byte(compose)}},
		Environment: vars,
	}, func(o *loader.Options) {
		o.SetProjectName(name, true)
		// Files named by env_file may only be added later.
		o.SkipResolveEnvironment = true
	})
	if err != nil {
		// The editor's user knows which file it is, and "false schema" is how
		// the validator says that a key doesn't exist.
		reason := strings.ReplaceAll(err.Error(), "validating "+file+": ", "")
		reason = strings.ReplaceAll(reason, "false schema", "is not a known setting")
		return &Error{ErrInvalid, "compose file is not valid: " + reason}
	}
	if len(project.Services) == 0 {
		return &Error{ErrInvalid, "compose file has no services"}
	}
	return nil
}
