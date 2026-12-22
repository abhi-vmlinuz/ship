package doctor

import (
	"os"
	"path/filepath"
	"strings"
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

func TestDoctorGuidesOnboardingWhenSigningKeyMissing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, c := range Checks() {
		if c.Check == "signing key" && c.Status == "missing" && strings.Contains(c.Detail, "ship onboard") {
			return
		}
	}
	t.Fatalf("missing signing key check did not mention ship onboard: %+v", Checks())
}

func TestDoctorRequiresGlabForGitLabProjectsNotGh(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	if err := config.SaveProject(repo, config.Project{Name: "gl", Forge: "gitlab"}); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveRegistry([]string{repo}); err != nil {
		t.Fatal(err)
	}
	checks := Checks()
	if got := statusOf(checks, "glab"); got != "missing" {
		t.Fatalf("glab = %q, want missing for a GitLab project: %+v", got, checks)
	}
	if got := statusOf(checks, "gh"); got == "missing" {
		t.Fatalf("gh must not be required for a GitLab-only project: %+v", checks)
	}
	for _, want := range []string{"glab auth", "signing key"} {
		if statusOf(checks, want) == "" {
			t.Fatalf("missing %s check: %+v", want, checks)
		}
	}
}
