package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func statusOf(checks []Check, name string) string {
	for _, c := range checks {
		if c.Check == name {
			return c.Status
		}
	}
	return ""
}

func TestChecksReportOSAndTools(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	checks := Checks()
	if statusOf(checks, "os") != "ok" {
		t.Fatalf("checks = %+v", checks)
	}
	if statusOf(checks, "dpkg-deb") == "" || statusOf(checks, "xbps-create") == "" {
		t.Fatalf("missing packaging tool rows: %+v", checks)
	}
}

func TestRpmbuildWarnsWithoutProjects(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir()) // every tool missing
	got := statusOf(Checks(), "rpmbuild")
	if got != "warn" {
		t.Fatalf("rpmbuild = %q, want warn when nothing needs it", got)
	}
}

func TestRpmbuildMissingWhenAProjectRequestsIt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	repo := t.TempDir()
	if err := config.SaveProject(repo, config.Project{Name: "x", Package: config.ProjectPackage{Formats: []string{"tar.gz", "rpm"}}}); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveRegistry([]string{repo}); err != nil {
		t.Fatal(err)
	}
	got := statusOf(Checks(), "rpmbuild")
	if got != "missing" {
		t.Fatalf("rpmbuild = %q, want missing when a project requests rpm", got)
	}
}

func TestChecksIncludeRegisteredProjects(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	config.SaveProject(repo, config.Project{Name: "x"})
	config.SaveRegistry([]string{repo})
	found := false
	for _, c := range Checks() {
		if c.Check == repo && c.Status == "ok" {
			found = true
		}
	}
	if !found {
		t.Fatalf("registered project not reported")
	}
}

func TestDoctorReportsMissingRustCrossLinker(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	if err := config.SaveProject(repo, config.Project{
		Name:  "rusty",
		Build: config.ProjectBuild{Adapter: "rust", Targets: []string{"linux/arm64"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveRegistry([]string{repo}); err != nil {
		t.Fatal(err)
	}
	// With rustup absent every rust cross check fails; it must be visible.
	var found bool
	for _, c := range Checks() {
		if c.Check == "rust rusty linux/arm64" && c.Status == "missing" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing rust target check: %+v", Checks())
	}
}
