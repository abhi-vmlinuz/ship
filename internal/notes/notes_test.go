package notes

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func commit(t *testing.T, dir, msg string) {
	t.Helper()
	f, _ := os.CreateTemp(dir, "f")
	f.WriteString(msg)
	f.Close()
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", msg)
}

func TestNotesGroupsConventionalCommits(t *testing.T) {
	repo := initRepo(t)
	runGit(t, repo, "tag", "v1.0.0")
	commit(t, repo, "feat: add table output")
	commit(t, repo, "fix: handle empty registry")
	commit(t, repo, "chore: tidy")
	got, err := Generate(repo, "v1.0.0", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"### Features", "- add table output", "### Fixes", "- handle empty registry"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "tidy") {
		t.Fatalf("chore leaked:\n%s", got)
	}
}
