package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/pipeline"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "t@example.com")
	runGit(t, dir, "config", "user.name", "t")
	runGit(t, dir, "remote", "add", "origin", "git@github.com:me/"+filepath.Base(dir)+".git")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func TestCollectProjects(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	repo := initRepo(t)
	runGit(t, repo, "tag", "v0.2.0")
	runGit(t, repo, "tag", "v0.1.0")
	os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("x"), 0o644)
	if err := config.SaveProject(repo, config.Project{Name: "demo", Forge: "github"}); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveRegistry([]string{repo}); err != nil {
		t.Fatal(err)
	}

	rows := CollectProjects()
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	r := rows[0]
	if r.Name != "demo" || r.Latest != "v0.2.0" || r.NextTag != "v0.2.1" || !r.Dirty {
		t.Fatalf("row = %+v", r)
	}
	if len(r.Tags) != 2 {
		t.Fatalf("row tags = %+v", r.Tags)
	}
}

func TestCollectProjectsShowsJournal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	repo := initRepo(t)
	config.SaveProject(repo, config.Project{Name: "demo"})
	config.SaveRegistry([]string{repo})

	jpath := pipeline.JournalPath("demo", "v0.1.0")
	j := &pipeline.Journal{Tag: "v0.1.0", Steps: map[string]pipeline.StepState{
		"preflight": {Status: pipeline.StatusDone},
		"build":     {Status: pipeline.StatusFailed},
	}}
	if err := j.Save(jpath); err != nil {
		t.Fatal(err)
	}

	rows := CollectProjects()
	if len(rows) != 1 || !strings.Contains(rows[0].Journal, "build") {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestCollectDetail(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	repo := initRepo(t)
	os.WriteFile(filepath.Join(repo, "v.go"), []byte("const Version = \"1.2.3\"\n"), 0o644)
	config.SaveProject(repo, config.Project{
		Name:    "demo",
		Build:   config.ProjectBuild{Adapter: "go", Targets: []string{"linux/amd64"}},
		Version: config.ProjectVersion{Files: []config.VersionFile{{Path: "v.go", Pattern: `const Version = "{{version}}"`}}},
	})

	row := ProjectRow{Name: "demo", Path: repo, Latest: "v1.0.0", NextTag: "v1.0.1", Targets: []string{"linux/amd64"}}
	detail := strings.Join(CollectDetail(row), "\n")
	for _, want := range []string{"branch", "adapter  go", "v1.0.0", "v.go = 1.2.3"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("missing %q in:\n%s", want, detail)
		}
	}
}

func TestCollectDetailWorkspace(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	repo := initRepo(t)
	config.SaveProject(repo, config.Project{
		Name:       "nexus",
		Prerelease: "beta",
		Build:      config.ProjectBuild{Adapter: "multi", Asset: "flat", Targets: []string{"linux/amd64"}},
		Components: []config.Component{
			{Name: "cli", Path: "cli", Adapter: "go", Bins: []string{"cli=example.com/nexus/cli"}},
			{Name: "agent", Path: "agent", Adapter: "rust"},
		},
	})
	row := ProjectRow{Name: "nexus", Path: repo, Latest: "v0.1.2-beta", NextTag: "v0.1.2-beta.1", Targets: []string{"linux/amd64"}}
	detail := strings.Join(CollectDetail(row), "\n")
	for _, want := range []string{"asset    flat", "pre      beta", "component cli (cli, go)", "component agent (agent, rust)"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("missing %q in:\n%s", want, detail)
		}
	}
}

func TestCollectReleaseMarksUnbuiltTargetsSkipped(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	repo := initRepo(t)
	config.SaveProject(repo, config.Project{
		Name:  "rxlsx-viewer",
		Build: config.ProjectBuild{Adapter: "rust", Targets: []string{"linux/amd64", "linux/arm64"}},
	})
	jpath := pipeline.JournalPath("rxlsx-viewer", "v0.1.0")
	j := &pipeline.Journal{
		Tag: "v0.1.0",
		Steps: map[string]pipeline.StepState{
			"preflight": {Status: pipeline.StatusDone},
			"bump":      {Status: pipeline.StatusDone},
			"build":     {Status: pipeline.StatusDone},
			"package":   {Status: pipeline.StatusDone},
			"sign":      {Status: pipeline.StatusDone},
			"tag":       {Status: pipeline.StatusDone},
			"publish":   {Status: pipeline.StatusDone},
		},
		Assets: []string{
			filepath.Join(filepath.Dir(jpath), "rxlsx-viewer_0.1.0_linux_amd64.tar.gz"),
			filepath.Join(filepath.Dir(jpath), "rxlsx-viewer-0.1.0-1.x86_64.rpm"),
		},
	}
	if err := j.Save(jpath); err != nil {
		t.Fatal(err)
	}
	row := ProjectRow{
		Name: "rxlsx-viewer", Path: repo, Latest: "v0.1.0", NextTag: "v0.1.1",
		Targets: []string{"linux/amd64", "linux/arm64"}, Formats: []string{"tar.gz", "rpm"},
	}
	r := CollectRelease(row)
	status := map[string]TargetRow{}
	counts := map[string]int{}
	for _, tg := range r.Targets {
		status[tg.Name] = tg
		counts[tg.Name]++
	}
	if counts["amd64/rpm"] != 1 || status["amd64/rpm"].Status != "ok" {
		t.Fatalf("amd64/rpm rows = %d status=%+v (all: %+v)", counts["amd64/rpm"], status["amd64/rpm"], r.Targets)
	}
	if counts["arm64/rpm"] != 1 || status["arm64/rpm"].Status != "skipped" {
		t.Fatalf("arm64/rpm rows = %d status=%+v (all: %+v)", counts["arm64/rpm"], status["arm64/rpm"], r.Targets)
	}
	if got := status["linux/amd64"].Status; got != "ok" {
		t.Fatalf("amd64 status = %q", got)
	}
	if got := status["linux/arm64"].Status; got != "skipped" {
		t.Fatalf("arm64 status = %q, want skipped (%+v)", got, status["linux/arm64"])
	}
	for _, ar := range r.ArtifactRows {
		if strings.Contains(ar.Name, "linux_arm64") || strings.Contains(ar.Name, "linux-arm64") {
			t.Fatalf("skipped target leaked pending artifact row: %+v", ar)
		}
	}
}
