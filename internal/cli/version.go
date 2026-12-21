package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
	"github.com/abhi-vmlinuz/ship/internal/release"
	"github.com/abhi-vmlinuz/ship/internal/ui"
	"github.com/abhi-vmlinuz/ship/internal/version"
)

type versionOut struct {
	Sources []versionSourceOut `json:"sources"`
	Tag     string             `json:"tag"`
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args)
	fsx := flag.NewFlagSet("version", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	asJSON := fsx.Bool("json", false, "json output")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	rest := fsx.Args()
	project := ""
	i := 0
	if i < len(rest) && rest[i] != "show" && rest[i] != "set" {
		project = rest[i]
		i++
	}
	action := "show"
	if i < len(rest) {
		action = rest[i]
		i++
	}
	dir, err := resolveProjectPath(project)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	p, err := config.LoadProject(dir)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	out := versionOut{Tag: "-"}
	if repo, err := detect.Repo(dir); err == nil {
		out.Tag = release.LatestTag(repo.Tags)
	}

	switch action {
	case "show":
		for _, vf := range p.Version.Files {
			src := versionSourceOut{Path: vf.Path, Pattern: vf.Pattern, Value: "?"}
			if v, err := version.ReadIn(filepath.Join(dir, vf.Path), vf.Section, vf.Pattern); err == nil {
				src.Value = v
			}
			out.Sources = append(out.Sources, src)
		}
	case "set":
		if i >= len(rest) {
			fmt.Fprintln(stderr, "ship: version set needs a version")
			return 2
		}
		newV := strings.TrimPrefix(rest[i], "v")
		if !semver.IsValid("v" + newV) {
			fmt.Fprintf(stderr, "ship: %q is not a valid semver version\n", rest[i])
			return 2
		}
		for _, vf := range p.Version.Files {
			if err := version.BumpIn(filepath.Join(dir, vf.Path), vf.Section, vf.Pattern, newV); err != nil {
				fmt.Fprintf(stderr, "ship: %v\n", err)
				return 1
			}
			out.Sources = append(out.Sources, versionSourceOut{Path: vf.Path, Pattern: vf.Pattern, Value: newV})
		}
	default:
		fmt.Fprintf(stderr, "ship: unknown version action %q\n", action)
		return 2
	}

	if *asJSON {
		if err := ui.JSON(stdout, out); err != nil {
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "latest tag: %s\n", out.Tag)
	for _, src := range out.Sources {
		fmt.Fprintf(stdout, "  %s = %s\n", src.Path, src.Value)
	}
	return 0
}
