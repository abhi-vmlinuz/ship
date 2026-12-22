package doctor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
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

	add("os", "ok", distroInfo())

	reg, _ := config.LoadRegistry()
	requested := map[string]bool{}
	needGH := len(reg) == 0
	needGLab := false
	for _, p := range reg {
		proj, err := config.LoadProject(p)
		if err != nil {
			continue
		}
		for _, f := range proj.Package.EffectiveFormats() {
			requested[f] = true
		}
		forge := proj.Forge
		if forge == "" {
			if st, err := detect.Repo(p); err == nil {
				forge = st.Forge
			}
		}
		switch forge {
		case "github":
			needGH = true
		case "gitlab":
			needGLab = true
		}
	}

	// required is always a failure when missing; otherwise it is a warning,
	// except for tools a registered project actually needs.
	tool := func(name, detail string, required bool) {
		if _, err := exec.LookPath(name); err != nil {
			if required {
				add(name, "missing", detail)
			} else {
				add(name, "warn", detail)
			}
			return
		}
		add(name, "ok", "found")
	}
	tool("git", "required", true)
	tool("gh", "required for GitHub releases", needGH)
	tool("glab", "required for GitLab releases", needGLab)
	tool("minisign", "required", true)
	tool("go", "optional: Go adapter", false)
	tool("cargo", "optional: Rust adapter", false)
	tool("rpmbuild", "needed for the rpm format", requested["rpm"])
	tool("dpkg-deb", "only to inspect deb packages; ship builds them itself", false)
	tool("xbps-create", "only to inspect xbps packages; ship builds them itself", false)

	g, err := config.LoadGlobal()
	if err != nil {
		add("config", "missing", err.Error())
	} else if g.Sign.Key == "" {
		add("signing key", "missing", "run ship onboard (or set [sign].key)")
	} else if _, err := os.Stat(g.Sign.Key); err != nil {
		add("signing key", "missing", g.Sign.Key)
	} else if g.Sign.PublicKey == "" {
		add("signing key", "missing", "public key missing; run ship onboard or set [sign].public_key")
	} else {
		add("signing key", "ok", g.Sign.Key)
	}

	if needGH {
		if out, err := exec.Command("gh", "auth", "status").CombinedOutput(); err != nil {
			add("gh auth", "missing", string(out))
		} else {
			add("gh auth", "ok", "authenticated")
		}
	}
	if needGLab {
		if out, err := exec.Command("glab", "auth", "status").CombinedOutput(); err != nil {
			add("glab auth", "missing", string(out))
		} else {
			add("glab auth", "ok", "authenticated")
		}
	}

	for _, p := range reg {
		if _, err := os.Stat(filepath.Join(p, ".git")); err != nil {
			add(p, "missing", "not a git repo")
			continue
		}
		proj, err := config.LoadProject(p)
		if err != nil {
			add(p, "warn", "no ship.toml (run ship add)")
			continue
		}
		add(p, "ok", "registered")
		if proj.Build.Adapter != "rust" {
			continue
		}
		ad, ok := adapter.Get("rust")
		validator, _ := ad.(adapter.TargetValidator)
		if !ok || validator == nil {
			continue
		}
		for _, name := range proj.Build.Targets {
			tg, err := adapter.ParseTarget(name)
			if err != nil {
				add(fmt.Sprintf("rust %s %s", proj.Name, name), "missing", err.Error())
				continue
			}
			detail := "ready"
			status := "ok"
			if err := validator.ValidateTarget(tg); err != nil {
				detail = err.Error()
				status = "missing"
			}
			add(fmt.Sprintf("rust %s %s", proj.Name, name), status, detail)
		}
	}
	return checks
}

// distroInfo names the OS and machine, e.g. "Void Linux x86_64".
func distroInfo() string {
	arch := runtime.GOARCH
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS + "/" + arch
	}
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(v, "\"") + " " + arch
		}
	}
	return runtime.GOOS + "/" + arch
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
