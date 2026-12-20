package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/history"
	"github.com/abhi-vmlinuz/ship/internal/ui"
)

func runLog(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args, "--n")
	fsx := flag.NewFlagSet("log", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	n := fsx.Int("n", 10, "number of entries")
	asJSON := fsx.Bool("json", false, "json output")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	entries, err := history.Read(filepath.Join(config.StateDir(), "history.jsonl"), *n)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	if *asJSON {
		if err := ui.JSON(stdout, entries); err != nil {
			return 1
		}
		return 0
	}
	rows := make([][]string, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, []string{e.At, e.Project, e.Tag})
	}
	ui.Table(stdout, []string{"WHEN", "PROJECT", "TAG"}, rows)
	return 0
}
