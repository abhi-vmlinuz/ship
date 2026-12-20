package config

import (
	"os"
	"path/filepath"
)

// ConfigDir returns the ship config directory, honoring XDG_CONFIG_HOME.
func ConfigDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "ship")
	}
	return filepath.Join(os.Getenv("HOME"), ".config", "ship")
}

// StateDir returns the ship state directory, honoring XDG_STATE_HOME.
func StateDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "ship")
	}
	return filepath.Join(os.Getenv("HOME"), ".local", "state", "ship")
}
