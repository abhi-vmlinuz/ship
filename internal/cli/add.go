package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/project"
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
	p, checks, err := project.Add(abs, *name, *forge)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "added %s (%s/%s/%s)\n", p.Name, p.Forge, p.Owner, p.Repo)
	fmt.Fprintf(stdout, "  adapter: %s\n", p.Build.Adapter)
	fmt.Fprintf(stdout, "  targets: %v\n", p.Build.Targets)
	if len(p.Build.Bins) > 0 {
		fmt.Fprintf(stdout, "  bins: %v\n", p.Build.Bins)
	}
	for _, c := range p.Components {
		fmt.Fprintf(stdout, "  component: %s (%s, adapter %s)\n", c.Name, c.Path, c.Adapter)
	}
	for _, c := range checks {
		fmt.Fprintf(stdout, "[check] %s\n", c)
	}
	return 0
}
