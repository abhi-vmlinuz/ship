package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"golang.org/x/mod/semver"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
	"github.com/abhi-vmlinuz/ship/internal/ui"
)

type lsRow struct {
	Name   string `json:"name"`
	Forge  string `json:"forge"`
	Latest string `json:"latest"`
	Dirty  bool   `json:"dirty"`
	Path   string `json:"path"`
}

func runLs(args []string, stdout, stderr io.Writer) int {
	fsx := flag.NewFlagSet("ls", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	asJSON := fsx.Bool("json", false, "json output")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	paths, err := config.LoadRegistry()
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	rows := make([]lsRow, 0, len(paths))
	for _, path := range paths {
		r := lsRow{Path: path, Forge: "?", Latest: "-"}
		if p, err := config.LoadProject(path); err == nil {
			r.Name, r.Forge = p.Name, p.Forge
		}
		if st, err := detect.Repo(path); err == nil {
			r.Forge = st.Forge
			r.Latest = latestTag(st.Tags)
			r.Dirty = st.Dirty
			if r.Name == "" {
				r.Name = st.Name
			}
		}
		if r.Name == "" {
			r.Name = filepath.Base(path)
		}
		rows = append(rows, r)
	}
	if *asJSON {
		if err := ui.JSON(stdout, rows); err != nil {
			return 1
		}
		return 0
	}
	table := make([][]string, 0, len(rows))
	for _, r := range rows {
		dirty := ""
		if r.Dirty {
			dirty = "dirty"
		}
		table = append(table, []string{r.Name, r.Forge, r.Latest, dirty})
	}
	ui.Table(stdout, []string{"NAME", "FORGE", "LATEST", "TREE"}, table)
	return 0
}

// latestTag returns the highest valid semver tag, or "-".
func latestTag(tags []string) string {
	best := ""
	for _, t := range tags {
		if semver.IsValid(t) && (best == "" || semver.Compare(t, best) > 0) {
			best = t
		}
	}
	if best == "" {
		return "-"
	}
	return best
}
