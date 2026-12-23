package config

import (
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"

	"github.com/abhi-vmlinuz/ship/internal/fileutil"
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

// PackageFile maps a repo path into a native package. Source is relative to
// the project root; directories are expanded recursively. Path is the install
// path relative to the filesystem root (defaults to Source). Mode is an octal
// string such as "0644" or "0755" (default 0644). Config marks the file as a
// configuration file (deb conffiles, rpm %config(noreplace), xbps conf_files).
type PackageFile struct {
	Source string `toml:"source"`
	Path   string `toml:"path,omitempty"`
	Mode   string `toml:"mode,omitempty"`
	Config bool   `toml:"config,omitempty"`
}

// ProjectScripts points at maintainer scripts for each native package format.
// Script paths are relative to the project root (or absolute).
type ProjectScripts struct {
	Preinst  string `toml:"preinst,omitempty"`
	Postinst string `toml:"postinst,omitempty"`
	Prerm    string `toml:"prerm,omitempty"`
	Postrm   string `toml:"postrm,omitempty"`
	Pre      string `toml:"pre,omitempty"`
	Post     string `toml:"post,omitempty"`
	Preun    string `toml:"preun,omitempty"`
	Postun   string `toml:"postun,omitempty"`
	Install  string `toml:"install,omitempty"`
	Remove   string `toml:"remove,omitempty"`
}

// ProjectPackage selects the installable artifacts built beside the tarball.
type ProjectPackage struct {
	Formats     []string        `toml:"formats"`
	Maintainer  string          `toml:"maintainer"`
	Description string          `toml:"description"`
	License     string          `toml:"license"`
	Homepage    string          `toml:"homepage"`
	Group       string          `toml:"group,omitempty"`
	User        string          `toml:"user,omitempty"`
	Files       []PackageFile   `toml:"files,omitempty"`
	Scripts     *ProjectScripts `toml:"scripts,omitempty"`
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

// ProjectUpdate is the build-time update policy committed with an app. It
// pins the trust anchor (public key), source repo, expected binary and the
// self-replacement rules. Empty fields inherit project/global defaults or the
// built-in safe defaults.
type ProjectUpdate struct {
	Enabled                 bool     `toml:"enabled"`
	Owner                   string   `toml:"owner,omitempty"`
	Repo                    string   `toml:"repo,omitempty"`
	Binary                  string   `toml:"binary,omitempty"`
	Asset                   string   `toml:"asset,omitempty"`
	PublicKey               string   `toml:"public_key,omitempty"`
	Channel                 string   `toml:"channel,omitempty"`
	HealthCommand           []string `toml:"health_command,omitempty"`
	AllowPackageReplacement bool     `toml:"allow_package_replacement,omitempty"`
	KeepBackup              *bool    `toml:"keep_backup,omitempty"`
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
	Update     ProjectUpdate  `toml:"update,omitempty"`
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
	return fileutil.WriteFile(filepath.Join(dir, "ship.toml"), b, 0o644)
}
