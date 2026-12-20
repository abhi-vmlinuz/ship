package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/ui"
)

type check struct {
	Check  string `json:"check"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

func runDoctor(args []string, stdout, stderr io.Writer) int {
	fsx := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	asJSON := fsx.Bool("json", false, "json output")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	var checks []check
	add := func(name, status, detail string) { checks = append(checks, check{name, status, detail}) }

	for _, tool := range []struct {
		name     string
		required bool
	}{{"git", true}, {"gh", true}, {"minisign", true}, {"go", false}, {"cargo", false}} {
		if _, err := exec.LookPath(tool.name); err != nil {
			if tool.required {
				add(tool.name, "missing", "not on PATH")
			} else {
				add(tool.name, "warn", "not on PATH")
			}
		} else {
			add(tool.name, "ok", "found")
		}
	}

	g, err := config.LoadGlobal()
	if err != nil {
		add("config", "missing", err.Error())
	} else if g.Sign.Key == "" {
		add("signing key", "missing", "set [sign].key")
	} else if _, err := os.Stat(g.Sign.Key); err != nil {
		add("signing key", "missing", g.Sign.Key)
	} else {
		add("signing key", "ok", g.Sign.Key)
	}

	if out, err := exec.Command("gh", "auth", "status").CombinedOutput(); err != nil {
		add("gh auth", "missing", string(out))
	} else {
		add("gh auth", "ok", "authenticated")
	}

	reg, _ := config.LoadRegistry()
	for _, p := range reg {
		if _, err := os.Stat(filepath.Join(p, ".git")); err != nil {
			add(p, "missing", "not a git repo")
			continue
		}
		if _, err := config.LoadProject(p); err != nil {
			add(p, "warn", "no ship.toml (run ship add)")
			continue
		}
		add(p, "ok", "registered")
	}

	bad := 0
	for _, c := range checks {
		if c.Status == "missing" {
			bad++
		}
	}
	if *asJSON {
		if err := ui.JSON(stdout, checks); err != nil {
			return 1
		}
	} else {
		for _, c := range checks {
			fmt.Fprintf(stdout, "%-7s %-30s %s\n", c.Status, c.Check, c.Detail)
		}
	}
	if bad > 0 {
		return 1
	}
	return 0
}
