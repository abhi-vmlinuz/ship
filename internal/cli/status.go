package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
	"github.com/abhi-vmlinuz/ship/internal/provider"
	"github.com/abhi-vmlinuz/ship/internal/release"
	"github.com/abhi-vmlinuz/ship/internal/ui"
	"github.com/abhi-vmlinuz/ship/internal/version"
)

type versionSourceOut struct {
	Path    string `json:"path"`
	Pattern string `json:"pattern"`
	Value   string `json:"value"`
}

type statusOut struct {
	Path           string             `json:"path"`
	Name           string             `json:"name"`
	Forge          string             `json:"forge"`
	Owner          string             `json:"owner"`
	Repo           string             `json:"repo"`
	Branch         string             `json:"branch"`
	Head           string             `json:"head"`
	Dirty          bool               `json:"dirty"`
	LatestTag      string             `json:"latest_tag"`
	Release        string             `json:"release"`
	Adapter        string             `json:"adapter"`
	Targets        []string           `json:"targets"`
	Bins           []string           `json:"bins"`
	Components     []statusComponent  `json:"components,omitempty"`
	VersionSources []versionSourceOut `json:"version_sources"`
}

type statusComponent struct {
	Name    string   `json:"name"`
	Path    string   `json:"path"`
	Adapter string   `json:"adapter"`
	Bins    []string `json:"bins,omitempty"`
}

func runStatus(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args)
	fsx := flag.NewFlagSet("status", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	asJSON := fsx.Bool("json", false, "json output")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	arg := ""
	if fsx.NArg() > 0 {
		arg = fsx.Arg(0)
	}
	dir, err := resolveProjectPath(arg)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	st := statusOut{Path: dir, Release: "unknown", LatestTag: "-"}
	if p, err := config.LoadProject(dir); err == nil {
		st.Name, st.Forge, st.Owner, st.Repo = p.Name, p.Forge, p.Owner, p.Repo
		st.Adapter, st.Targets, st.Bins = p.Build.Adapter, p.Build.Targets, p.Build.Bins
		for _, c := range p.Components {
			st.Components = append(st.Components, statusComponent{Name: c.Name, Path: c.Path, Adapter: c.Adapter, Bins: c.Bins})
		}
		for _, vf := range p.Version.Files {
			src := versionSourceOut{Path: vf.Path, Pattern: vf.Pattern, Value: "?"}
			if v, err := version.ReadIn(filepath.Join(dir, vf.Path), vf.Section, vf.Pattern); err == nil {
				src.Value = v
			}
			st.VersionSources = append(st.VersionSources, src)
		}
	}
	if repo, err := detect.Repo(dir); err == nil {
		if st.Owner == "" {
			st.Owner = repo.Owner
		}
		if st.Repo == "" {
			st.Repo = repo.Name
		}
		if st.Forge == "" {
			st.Forge = repo.Forge
		}
		st.Branch, st.Head, st.Dirty = repo.Branch, repo.Head, repo.Dirty
		st.LatestTag = release.LatestTag(repo.Tags)
		if st.Name == "" {
			st.Name = repo.Name
		}
		if st.Forge != "" && st.Forge != "?" && st.LatestTag != "-" {
			if prov, err := provider.New(st.Forge); err == nil {
				if exists, err := prov.ReleaseExists(context.Background(), st.Owner, st.Repo, st.LatestTag); err == nil {
					if exists {
						st.Release = "yes"
					} else {
						st.Release = "no"
					}
				}
			}
		}
	}
	if *asJSON {
		if err := ui.JSON(stdout, st); err != nil {
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "%s (%s/%s/%s)\n", st.Name, st.Forge, st.Owner, st.Repo)
	fmt.Fprintf(stdout, "  path:     %s\n", st.Path)
	fmt.Fprintf(stdout, "  branch:   %s @ %s\n", st.Branch, st.Head)
	fmt.Fprintf(stdout, "  latest:   %s (release: %s)\n", st.LatestTag, st.Release)
	fmt.Fprintf(stdout, "  adapter:  %s %v\n", st.Adapter, st.Targets)
	for _, c := range st.Components {
		fmt.Fprintf(stdout, "  component: %s (%s, %s)\n", c.Name, c.Path, c.Adapter)
	}
	for _, src := range st.VersionSources {
		fmt.Fprintf(stdout, "  version:  %s = %s (%s)\n", src.Path, src.Value, src.Pattern)
	}
	return 0
}

// resolveProjectPath turns a registry name, a path, or nothing into a directory.
func resolveProjectPath(arg string) (string, error) {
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
