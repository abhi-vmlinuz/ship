package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
)

func runInit(args []string, stdout, stderr io.Writer) int {
	fsx := flag.NewFlagSet("init", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	lang := fsx.String("lang", "", "force an adapter")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	if _, err := os.Stat(filepath.Join(dir, "ship.toml")); err == nil {
		fmt.Fprintln(stderr, "ship: ship.toml already exists")
		return 1
	}
	det, ad, ok := adapter.Detect(dir)
	if !ok {
		fmt.Fprintln(stderr, "ship: no adapter matched")
		return 1
	}
	if *lang != "" {
		forced, ok := adapter.Get(*lang)
		if !ok {
			fmt.Fprintf(stderr, "ship: unknown adapter %q\n", *lang)
			return 1
		}
		ad = forced
	}
	g, err := config.LoadGlobal()
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	p := config.Project{
		Name:    filepath.Base(dir),
		Build:   config.ProjectBuild{Adapter: ad.Name(), Targets: g.Build.Targets, Bins: det.Bins},
		Payload: config.ProjectPayload{Files: det.Payload},
	}
	if repo, err := detect.Repo(dir); err == nil {
		p.Forge, p.Owner, p.Repo = repo.Forge, repo.Owner, repo.Name
	}
	for _, src := range det.VersionSources {
		if src.Kind == adapter.VersionRegex {
			p.Version.Files = append(p.Version.Files, config.VersionFile{Path: src.Path, Pattern: src.Pattern, Section: src.Section})
		}
	}
	if err := config.SaveProject(dir, p); err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s\n", filepath.Join(dir, "ship.toml"))
	for _, w := range det.Warnings {
		fmt.Fprintf(stdout, "[check] %s\n", w)
	}
	fmt.Fprintln(stdout, "next: ship add .")
	return 0
}
