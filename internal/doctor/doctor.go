package doctor

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

// Check is one environment or project check.
type Check struct {
	Check  string `json:"check"`
	Status string `json:"status"` // ok, warn, missing
	Detail string `json:"detail"`
}

// Checks inspects the environment and every registered project.
func Checks() []Check {
	var checks []Check
	add := func(name, status, detail string) { checks = append(checks, Check{name, status, detail}) }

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
	return checks
}

// ExitCode is 1 when any check is missing, else 0.
func ExitCode(checks []Check) int {
	for _, c := range checks {
		if c.Status == "missing" {
			return 1
		}
	}
	return 0
}
