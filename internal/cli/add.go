package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
)

func runAdd(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args, "--name", "--forge")
	fsx := flag.NewFlagSet("add", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	name := fsx.String("name", "", "project name override")
	forge := fsx.String("forge", "", "forge override")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	path := ""
	if fsx.NArg() > 0 {
		path = fsx.Arg(0)
	} else {
		path, _ = os.Getwd()
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	p, checks, err := addProject(abs, *name, *forge)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	if err := registerPath(abs); err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "added %s (%s/%s/%s)\n", p.Name, p.Forge, p.Owner, p.Repo)
	fmt.Fprintf(stdout, "  adapter: %s\n", p.Build.Adapter)
	fmt.Fprintf(stdout, "  targets: %v\n", p.Build.Targets)
	if len(p.Build.Bins) > 0 {
		fmt.Fprintf(stdout, "  bins: %v\n", p.Build.Bins)
	}
	for _, c := range checks {
		fmt.Fprintf(stdout, "[check] %s\n", c)
	}
	return 0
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
	set(&dst.Sign.Key, src.Sign.Key)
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

// registerPath adds a repo to the registry once.
func registerPath(abs string) error {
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

// addProject detects a repo and writes ship.toml when absent.
func addProject(abs, name, forge string) (config.Project, []string, error) {
	if _, err := os.Stat(filepath.Join(abs, ".git")); err != nil {
		return config.Project{}, nil, fmt.Errorf("%s is not a git repository", abs)
	}
	repo, err := detect.Repo(abs)
	if err != nil {
		return config.Project{}, nil, err
	}
	det, ad, ok := adapter.Detect(abs)
	if !ok {
		return config.Project{}, nil, fmt.Errorf("no adapter matched %s", abs)
	}
	g, err := config.LoadGlobal()
	if err != nil {
		return config.Project{}, nil, err
	}
	p := config.Project{
		Name: repo.Name, Forge: repo.Forge, Owner: repo.Owner, Repo: repo.Name, Path: abs,
		Build:   config.ProjectBuild{Adapter: ad.Name(), Targets: g.Build.Targets, Bins: det.Bins},
		Payload: config.ProjectPayload{Files: det.Payload},
	}
	for _, src := range det.VersionSources {
		if src.Kind == adapter.VersionRegex {
			p.Version.Files = append(p.Version.Files, config.VersionFile{Path: src.Path, Pattern: src.Pattern, Section: src.Section})
		}
	}
	if p.Sign.Key == "" {
		p.Sign.Key = g.Sign.Key
	}
	if name != "" {
		p.Name = name
	}
	if forge != "" {
		p.Forge = forge
	}
	checks := append([]string{}, det.Warnings...)
	if _, err := os.Stat(filepath.Join(abs, "ship.toml")); errors.Is(err, fs.ErrNotExist) {
		if err := config.SaveProject(abs, p); err != nil {
			return p, checks, err
		}
	} else {
		existing, err := config.LoadProject(abs)
		if err != nil {
			return p, checks, err
		}
		merged, changed := mergeProject(existing, p)
		if changed {
			if err := config.SaveProject(abs, merged); err != nil {
				return p, checks, err
			}
			checks = append(checks, "merged missing fields into existing ship.toml")
		} else {
			checks = append(checks, "ship.toml already complete")
		}
		p = merged
	}
	if g.Sign.Key == "" {
		checks = append(checks, "no signing key configured (set [sign].key)")
	}
	return p, checks, nil
}
