package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

type BuildConfig struct {
	Concurrency int      `toml:"concurrency"`
	Targets     []string `toml:"targets"`
}

type SignConfig struct {
	Key       string `toml:"key"`
	PublicKey string `toml:"public_key"`
}

type Global struct {
	Build BuildConfig `toml:"build"`
	Sign  SignConfig  `toml:"sign"`
}

// DefaultGlobal is what LoadGlobal returns when no config file exists.
func DefaultGlobal() Global {
	return Global{
		Build: BuildConfig{Concurrency: 4, Targets: []string{"linux/amd64", "linux/arm64"}},
	}
}

func LoadGlobal() (Global, error) {
	g := DefaultGlobal()
	b, err := os.ReadFile(filepath.Join(ConfigDir(), "config.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return g, nil
	}
	if err != nil {
		return g, err
	}
	if err := toml.Unmarshal(b, &g); err != nil {
		return g, err
	}
	return g, nil
}

func SaveGlobal(g Global) error {
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		return err
	}
	b, err := toml.Marshal(g)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(ConfigDir(), "config.toml"), b, 0o644)
}
