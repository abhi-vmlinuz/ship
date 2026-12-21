package config

import (
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

type VersionFile struct {
	Path    string `toml:"path"`
	Pattern string `toml:"pattern"`
	Section string `toml:"section,omitempty"`
}

type ProjectBuild struct {
	Adapter string   `toml:"adapter"`
	Command string   `toml:"command"`
	Asset   string   `toml:"asset"`
	Targets []string `toml:"targets"`
	Env     []string `toml:"env"`
	Bins    []string `toml:"bins"`
}

type ProjectVersion struct {
	Files   []VersionFile `toml:"files"`
	LDFlags string        `toml:"ldflags"`
}

type ProjectPayload struct {
	Files   []string `toml:"files"`
	Install string   `toml:"install"`
}

type ProjectSign struct {
	Key string `toml:"key"`
}

// ProjectPackage selects the installable artifacts built beside the tarball.
type ProjectPackage struct {
	Formats     []string `toml:"formats"`
	Maintainer  string   `toml:"maintainer"`
	Description string   `toml:"description"`
	License     string   `toml:"license"`
	Homepage    string   `toml:"homepage"`
}

// EffectiveFormats is the configured list, defaulting to the tarball only.
func (p ProjectPackage) EffectiveFormats() []string {
	if len(p.Formats) == 0 {
		return []string{"tar.gz"}
	}
	return p.Formats
}

// Component is one buildable unit inside a multi-language repo. Path is
// relative to the project root; Bins and Command are interpreted inside it.
type Component struct {
	Name    string   `toml:"name"`
	Path    string   `toml:"path"`
	Adapter string   `toml:"adapter"`
	Bins    []string `toml:"bins,omitempty"`
	Command string   `toml:"command,omitempty"`
	Env     []string `toml:"env,omitempty"`
}

// Project is a repo's ship.toml plus the directory it was loaded from.
type Project struct {
	Name       string         `toml:"name"`
	Forge      string         `toml:"forge"`
	Owner      string         `toml:"owner"`
	Repo       string         `toml:"repo"`
	Prerelease string         `toml:"prerelease,omitempty"`
	Path       string         `toml:"-"`
	Build      ProjectBuild   `toml:"build"`
	Components []Component    `toml:"components,omitempty"`
	Version    ProjectVersion `toml:"version"`
	Payload    ProjectPayload `toml:"payload"`
	Sign       ProjectSign    `toml:"sign"`
	Package    ProjectPackage `toml:"package"`
}

func LoadProject(dir string) (Project, error) {
	var p Project
	f, err := os.Open(filepath.Join(dir, "ship.toml"))
	if err != nil {
		return p, err
	}
	defer f.Close()
	dec := toml.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, err
	}
	p.Path = dir
	return p, nil
}

func SaveProject(dir string, p Project) error {
	b, err := toml.Marshal(p)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "ship.toml"), b, 0o644)
}
