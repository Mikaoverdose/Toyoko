package test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The server must not gain a way to touch Docker, and the agent must not know
// about logins and other hosts. Both live under internal/, so the compiler
// would allow it.
func TestServerAndAgentStaySeparate(t *testing.T) {
	const server, agent = "toyoko/internal/server", "toyoko/internal/agent"
	forbidden := map[string][]string{
		"../toyoko/toyoko/toyoko-server": {agent},
		"../toyoko/internal/server":      {agent},
		"../toyoko/toyoko/toyoko-agent":  {server},
		"../toyoko/internal/agent":       {server},
		// Shared code would carry one into the other.
		"../toyoko/internal/protocol": {server, agent},
		"../toyoko/internal/sqlite":   {server, agent},
		"../toyoko/internal/datadir":  {server, agent},
	}
	for dir, prefixes := range forbidden {
		files := 0
		err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
			if err != nil || filepath.Ext(path) != ".go" {
				return err
			}
			files++
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				for _, prefix := range prefixes {
					if imported == prefix || strings.HasPrefix(imported, prefix+"/") {
						t.Errorf("%s imports %s", path, imported)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if files == 0 {
			t.Errorf("no Go files in %s: did it move?", dir)
		}
	}
}
