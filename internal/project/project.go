// Package project detects repositories and writes or registers their
// ship.toml. It is the shared engine behind `ship add`, `ship scan`,
// `ship init` and the MCP tools.
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
)

// Add detects a repo, writes or merges its ship.toml and registers it.
func Add(abs, name, forge string) (config.Project, []string, error) {
	if _, err := os.Stat(filepath.Join(abs, ".git")); err != nil {
		return config.Project{}, nil, fmt.Errorf("%s is not a git repository", abs)
	}
	p, checks, err := detectInto(abs)
	if err != nil {
		return p, checks, err
	}
	if name != "" {
		p.Name = name
	}
	if forge != "" {
		p.Forge = forge
	}
	p, checks, err = writeConfig(abs, p, checks)
	if err != nil {
		return p, checks, err
	}
	if err := Register(abs); err != nil {
		return p, checks, err
	}
	return p, checks, nil
}

// InitOptions configures Init.
type InitOptions struct {
	Dir     string
	Lang    string
	Formats []string // optional package formats beyond tar.gz
}

// Init detects a repo and writes ship.toml without registering it.
func Init(opts InitOptions) (config.Project, []string, error) {
	dir := opts.Dir
	if _, err := os.Stat(filepath.Join(dir, "ship.toml")); err == nil {
		return config.Project{}, nil, fmt.Errorf("ship.toml already exists in %s", dir)
	}
	p, checks, err := detectInto(dir)
	if err != nil {
		return p, checks, err
	}
	if opts.Lang != "" {
		a, ok := adapter.Get(opts.Lang)
		if !ok {
			return p, checks, fmt.Errorf("unknown adapter %q", opts.Lang)
		}
		p.Build.Adapter = a.Name()
	}
	if len(opts.Formats) > 0 {
		p.Package.Formats = []string{"tar.gz"}
		seen := map[string]bool{"tar.gz": true}
		for _, f := range opts.Formats {
			if !seen[f] {
				seen[f] = true
				p.Package.Formats = append(p.Package.Formats, f)
			}
		}
	}
	return writeConfig(dir, p, checks)
}

// Register adds a repo to the registry once.
func Register(abs string) error {
	reg, err := config.LoadRegistry()
	if err != nil {
		return err
	}
	for _, p := range reg {
		if p == abs {
			return nil
		}
	}
	return config.SaveRegistry(append(reg, abs))
}

// detectInto fills a project from the repo and the matching adapter.
func detectInto(dir string) (config.Project, []string, error) {
	g, err := config.LoadGlobal()
	if err != nil {
		return config.Project{}, nil, err
	}
	p := config.Project{Name: filepath.Base(dir), Path: dir}
	if repo, err := detect.Repo(dir); err == nil {
		p.Name, p.Forge, p.Owner, p.Repo = repo.Name, repo.Forge, repo.Owner, repo.Name
	}
	if !adapter.HasManifest(dir) {
		if comps := adapter.DetectWorkspace(dir); len(comps) > 0 {
			return fillWorkspace(p, comps, g)
		}
	}
	det, ad, ok := adapter.Detect(dir)
	if !ok {
		return p, nil, fmt.Errorf("no adapter matched %s", dir)
	}
	p.Build = config.ProjectBuild{Adapter: ad.Name(), Targets: g.Build.Targets, Bins: det.Bins}
	p.Payload = config.ProjectPayload{Files: det.Payload}
	for _, src := range det.VersionSources {
		if src.Kind == adapter.VersionRegex {
			p.Version.Files = append(p.Version.Files, config.VersionFile{Path: src.Path, Pattern: src.Pattern, Section: src.Section})
		}
	}
	checks := append([]string{}, det.Warnings...)
	if g.Sign.Key == "" {
		checks = append(checks, "no signing key configured (set [sign].key)")
	}
	return p, checks, nil
}

// fillWorkspace builds one project from the manifest-backed subdirectories.
func fillWorkspace(p config.Project, comps []adapter.ComponentDetection, g config.Global) (config.Project, []string, error) {
	p.Build = config.ProjectBuild{Adapter: "multi", Targets: g.Build.Targets}
	checks := []string{fmt.Sprintf("detected %d components", len(comps))}
	for _, c := range comps {
		p.Components = append(p.Components, config.Component{
			Name: c.Path, Path: c.Path, Adapter: c.Adapter.Name(), Bins: c.Detection.Bins,
		})
		for _, src := range c.Detection.VersionSources {
			if src.Kind == adapter.VersionRegex {
				p.Version.Files = append(p.Version.Files, config.VersionFile{
					Path: filepath.ToSlash(filepath.Join(c.Path, src.Path)), Pattern: src.Pattern, Section: src.Section,
				})
			}
		}
		for _, pl := range c.Detection.Payload {
			p.Payload.Files = append(p.Payload.Files, filepath.ToSlash(filepath.Join(c.Path, pl)))
		}
		for _, w := range c.Detection.Warnings {
			checks = append(checks, c.Path+": "+w)
		}
	}
	if g.Sign.Key == "" {
		checks = append(checks, "no signing key configured (set [sign].key)")
	}
	return p, checks, nil
}

// writeConfig writes ship.toml, merging into an existing one.
func writeConfig(dir string, p config.Project, checks []string) (config.Project, []string, error) {
	if _, err := os.Stat(filepath.Join(dir, "ship.toml")); errors.Is(err, fs.ErrNotExist) {
		if err := config.SaveProject(dir, p); err != nil {
			return p, checks, err
		}
		return p, checks, nil
	}
	existing, err := config.LoadProject(dir)
	if err != nil {
		return p, checks, err
	}
	merged, changed := mergeProject(existing, p)
	if changed {
		if err := config.SaveProject(dir, merged); err != nil {
			return p, checks, err
		}
		checks = append(checks, "merged missing fields into existing ship.toml")
	} else {
		checks = append(checks, "ship.toml already complete")
	}
	return merged, checks, nil
}

// mergeProject fills empty fields of dst from src.
func mergeProject(dst, src config.Project) (config.Project, bool) {
	changed := false
	set := func(d *string, v string) {
		if *d == "" && v != "" {
			*d = v
			changed = true
		}
	}
	set(&dst.Name, src.Name)
	set(&dst.Forge, src.Forge)
	set(&dst.Owner, src.Owner)
	set(&dst.Repo, src.Repo)
	set(&dst.Build.Adapter, src.Build.Adapter)
	if len(dst.Components) == 0 && len(src.Components) > 0 {
		dst.Components = src.Components
		changed = true
	}
	if len(dst.Build.Targets) == 0 && len(src.Build.Targets) > 0 {
		dst.Build.Targets = src.Build.Targets
		changed = true
	}
	if len(dst.Build.Bins) == 0 && len(src.Build.Bins) > 0 {
		dst.Build.Bins = src.Build.Bins
		changed = true
	}
	if len(dst.Version.Files) == 0 && len(src.Version.Files) > 0 {
		dst.Version.Files = src.Version.Files
		changed = true
	}
	if len(dst.Payload.Files) == 0 && len(src.Payload.Files) > 0 {
		dst.Payload.Files = src.Payload.Files
		changed = true
	}
	return dst, changed
}
