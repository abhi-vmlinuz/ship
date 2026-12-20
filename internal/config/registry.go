package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

type registryFile struct {
	Projects []string `toml:"projects"`
}

func LoadRegistry() ([]string, error) {
	b, err := os.ReadFile(filepath.Join(ConfigDir(), "projects.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r registryFile
	if err := toml.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	return r.Projects, nil
}

func SaveRegistry(paths []string) error {
	seen := make(map[string]bool, len(paths))
	uniq := make([]string, 0, len(paths))
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			uniq = append(uniq, p)
		}
	}
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		return err
	}
	b, err := toml.Marshal(registryFile{Projects: uniq})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(ConfigDir(), "projects.toml"), b, 0o644)
}
