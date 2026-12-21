package mcp

import (
	"os"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

// resolveProject turns a registered project name, a path, or nothing into a
// directory. It mirrors the CLI's resolution without importing it.
func resolveProject(arg string) (string, error) {
	if arg == "" {
		return os.Getwd()
	}
	reg, _ := config.LoadRegistry()
	for _, p := range reg {
		if proj, err := config.LoadProject(p); err == nil && proj.Name == arg {
			return p, nil
		}
	}
	return filepath.Abs(arg)
}
