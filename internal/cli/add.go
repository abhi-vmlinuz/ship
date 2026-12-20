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
			p.Version.Files = append(p.Version.Files, config.VersionFile{Path: src.Path, Pattern: src.Pattern})
		}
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
		checks = append(checks, "ship.toml exists, left untouched")
	}
	if g.Sign.Key == "" {
		checks = append(checks, "no signing key configured (set [sign].key)")
	}
	return p, checks, nil
}
