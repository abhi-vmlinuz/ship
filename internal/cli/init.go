package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/project"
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
	_, checks, err := project.Init(dir, *lang)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s\n", filepath.Join(dir, "ship.toml"))
	for _, w := range checks {
		fmt.Fprintf(stdout, "[check] %s\n", w)
	}
	fmt.Fprintln(stdout, "next: ship add .")
	return 0
}
