package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestReleaseEndToEnd(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dist := t.TempDir()
	t.Setenv("SHIP_LOCAL_DIR", dist)

	binDir := t.TempDir()
	script := `#!/bin/sh
sig=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-x" ]; then sig="$a"; fi
  prev="$a"
done
echo fake > "$sig"
`
	os.WriteFile(filepath.Join(binDir, "minisign"), []byte(script), 0o755)
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))

	key := filepath.Join(t.TempDir(), "minisign.key")
	os.WriteFile(key, []byte("k"), 0o600)
	if err := config.SaveGlobal(config.Global{Sign: config.SignConfig{Key: key}}); err != nil {
		t.Fatal(err)
	}

	repo := initRepo(t)
	os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/x\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "version.go"), []byte("package main\n\nconst Version = \"0.0.1\"\n"), 0o644)
	run(t, repo, "git", "add", "-A")
	run(t, repo, "git", "commit", "-q", "-m", "app")

	remote := filepath.Join(t.TempDir(), "remote.git")
	run(t, filepath.Dir(remote), "git", "init", "--bare", "-q", remote)
	run(t, repo, "git", "remote", "add", "origin", remote)
	run(t, repo, "git", "push", "-q", "-u", "origin", "HEAD")

	err := config.SaveProject(repo, config.Project{
		Name: "demo", Forge: "local", Owner: "o", Repo: "r",
		Build:   config.ProjectBuild{Adapter: "go", Bins: []string{"demo=."}, Targets: []string{"linux/amd64", "linux/arm64"}},
		Version: config.ProjectVersion{Files: []config.VersionFile{{Path: "version.go", Pattern: `const Version = "{{version}}"`}}},
		Sign:    config.ProjectSign{Key: key},
	})
	if err != nil {
		t.Fatal(err)
	}
	run(t, repo, "git", "add", "-A")
	run(t, repo, "git", "commit", "-q", "-m", "ship config")

	var out, errb bytes.Buffer
	if code := Run([]string{"release", repo, "--tag", "v0.1.0", "--formats", "deb", "--yes"}, &out, &errb); code != 0 {
		t.Fatalf("release exit = %d\nstdout: %s\nstderr: %s", code, out.String(), errb.String())
	}
	for _, name := range []string{"demo_0.1.0_linux_amd64.tar.gz", "demo_0.1.0_amd64.deb", "checksums.txt", "checksums.txt.minisig"} {
		if _, err := os.Stat(filepath.Join(dist, "v0.1.0", name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}

	// dry-run writes nothing
	out.Reset()
	errb.Reset()
	if code := Run([]string{"release", repo, "--tag", "v0.2.0", "--dry-run"}, &out, &errb); code != 0 {
		t.Fatalf("dry-run exit = %d: %s", code, errb.String())
	}
	if strings.Contains(out.String(), "released ") {
		t.Fatalf("dry-run claims it released: %q", out.String())
	}
	if tags, _ := exec.Command("git", "-C", repo, "tag", "--list", "v0.2.0").Output(); len(tags) != 0 {
		t.Fatal("dry-run created a tag")
	}
	if _, err := os.Stat(filepath.Join(config.StateDir(), "demo", "v0.2.0.json")); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote a journal: %v", err)
	}

	// publish-only retries the upload from the journal
	out.Reset()
	errb.Reset()
	if code := Run([]string{"release", repo, "--tag", "v0.1.0", "--publish-only", "--yes"}, &out, &errb); code != 0 {
		t.Fatalf("publish-only exit = %d: %s", code, errb.String())
	}

	// retag with --notes-file rebuilds and replaces the existing release notes
	notesFile := filepath.Join(t.TempDir(), "notes.md")
	notesText := "## Rebuilt release\n\n- updated binaries\n"
	if err := os.WriteFile(notesFile, []byte(notesText), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := Run([]string{"release", repo, "--tag", "v0.1.0", "--retag", "--notes-file", notesFile, "--yes"}, &out, &errb); code != 0 {
		t.Fatalf("retag exit = %d\nstdout: %s\nstderr: %s", code, out.String(), errb.String())
	}
	got, err := os.ReadFile(filepath.Join(dist, ".notes", "v0.1.0.md"))
	if err != nil || string(got) != notesText {
		t.Fatalf("retag notes = %q, err = %v", got, err)
	}
}

func TestAttachAddsPackagesToExistingRelease(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dist := t.TempDir()
	t.Setenv("SHIP_LOCAL_DIR", dist)

	binDir := t.TempDir()
	script := "#!/bin/sh\nsig=\"\"\nprev=\"\"\nfor a in \"$@\"; do\n  if [ \"$prev\" = \"-x\" ]; then sig=\"$a\"; fi\n  prev=\"$a\"\ndone\necho fake > \"$sig\"\n"
	os.WriteFile(filepath.Join(binDir, "minisign"), []byte(script), 0o755)
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))

	key := filepath.Join(t.TempDir(), "minisign.key")
	os.WriteFile(key, []byte("k"), 0o600)
	if err := config.SaveGlobal(config.Global{Sign: config.SignConfig{Key: key}}); err != nil {
		t.Fatal(err)
	}

	repo := initRepo(t)
	os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/x\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "version.go"), []byte("package main\n\nconst Version = \"0.0.1\"\n"), 0o644)
	run(t, repo, "git", "add", "-A")
	run(t, repo, "git", "commit", "-q", "-m", "app")
	remote := filepath.Join(t.TempDir(), "remote.git")
	run(t, filepath.Dir(remote), "git", "init", "--bare", "-q", remote)
	run(t, repo, "git", "remote", "add", "origin", remote)
	run(t, repo, "git", "push", "-q", "-u", "origin", "HEAD")

	err := config.SaveProject(repo, config.Project{
		Name: "demo", Forge: "local", Owner: "o", Repo: "r",
		Build:   config.ProjectBuild{Adapter: "go", Bins: []string{"demo=."}, Targets: []string{"linux/amd64", "linux/arm64"}},
		Version: config.ProjectVersion{Files: []config.VersionFile{{Path: "version.go", Pattern: `const Version = "{{version}}"`}}},
		Sign:    config.ProjectSign{Key: key},
	})
	if err != nil {
		t.Fatal(err)
	}
	run(t, repo, "git", "add", "-A")
	run(t, repo, "git", "commit", "-q", "-m", "ship config")

	var out, errb bytes.Buffer
	if code := Run([]string{"release", repo, "--tag", "v0.1.0", "--yes"}, &out, &errb); code != 0 {
		t.Fatalf("release: exit %d: %s", code, errb.String())
	}
	formats := "deb"
	if _, err := exec.LookPath("rpmbuild"); err == nil {
		formats = "deb,rpm"
	}
	out.Reset()
	errb.Reset()
	notesFile := filepath.Join(t.TempDir(), "release-notes.md")
	notesText := "## What changed\n\n- added packages\n"
	if err := os.WriteFile(notesFile, []byte(notesText), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"attach", repo, "--tag", "v0.1.0", "--formats", formats, "--notes-file", notesFile, "--yes"}, &out, &errb); code != 0 {
		t.Fatalf("attach: exit %d: %s", code, errb.String())
	}
	if got, err := os.ReadFile(filepath.Join(dist, ".notes", "v0.1.0.md")); err != nil || string(got) != notesText {
		t.Fatalf("release notes = %q, err=%v", got, err)
	}
	if entries, err := os.ReadDir(filepath.Join(dist, "v0.1.0")); err == nil {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Logf("release assets: %v", names)
	}
	for _, want := range []string{"demo_0.1.0_amd64.deb", "demo_0.1.0_arm64.deb"} {
		if _, err := os.Stat(filepath.Join(dist, "v0.1.0", want)); err != nil {
			t.Fatalf("%s not attached: %v", want, err)
		}
	}
	if formats == "deb,rpm" {
		if _, err := os.Stat(filepath.Join(dist, "v0.1.0", "demo-0.1.0-1.x86_64.rpm")); err != nil {
			t.Fatalf("rpm not attached: %v", err)
		}
		if !strings.Contains(errb.String(), "skipped rpm for linux_arm64") {
			t.Fatalf("arm64 rpm not skipped: %s", errb.String())
		}
	}
	sums, err := os.ReadFile(filepath.Join(dist, "v0.1.0", "checksums.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"demo_0.1.0_linux_amd64.tar.gz", "demo_0.1.0_amd64.deb"} {
		if !strings.Contains(string(sums), want) {
			t.Fatalf("checksums missing %s:\n%s", want, sums)
		}
	}
	if _, err := os.Stat(filepath.Join(dist, "v0.1.0", "checksums.txt.minisig")); err != nil {
		t.Fatal(err)
	}
}

func TestAttachRefusesMissingRelease(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("SHIP_LOCAL_DIR", t.TempDir())
	repo := initRepo(t)
	if err := config.SaveProject(repo, config.Project{Name: "demo", Forge: "local"}); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := Run([]string{"attach", repo, "--tag", "v9.9.9", "--formats", "deb"}, &out, &errb); code == 0 {
		t.Fatal("want failure for a missing release")
	}
	if !strings.Contains(errb.String(), "does not exist") {
		t.Fatalf("stderr = %q", errb.String())
	}
}
