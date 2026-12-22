package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestNextTagPre(t *testing.T) {
	cases := []struct{ latest, bump, pre, want string }{
		{"", "patch", "", "v0.1.0"},
		{"", "patch", "beta", "v0.1.0-beta"},
		{"v1.2.3", "patch", "", "v1.2.4"},
		{"v1.2.3", "minor", "", "v1.3.0"},
		{"v1.2.3", "major", "", "v2.0.0"},
		{"v0.1.2-beta", "patch", "", "v0.1.2"},
		{"v0.1.2-beta.2", "patch", "", "v0.1.2"},
		{"v0.1.2-beta", "patch", "beta", "v0.1.2-beta.1"},
		{"v0.1.2-beta.1", "patch", "beta", "v0.1.2-beta.2"},
		{"v0.1.2", "patch", "beta", "v0.1.3-beta"},
		{"v0.1.2", "minor", "rc", "v0.2.0-rc"},
		{"v0.1.2-beta.1", "minor", "beta", "v0.2.0-beta"},
	}
	for _, c := range cases {
		got, err := NextTagPre(c.latest, c.bump, c.pre)
		if err != nil || got != c.want {
			t.Fatalf("NextTagPre(%q,%q,%q) = %q, %v; want %q", c.latest, c.bump, c.pre, got, err, c.want)
		}
	}
}

func TestResolveReleaseTagRetagDefaultsToLatest(t *testing.T) {
	dir := t.TempDir()
	mustGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	mustGit("init", "-q")
	mustGit("config", "user.email", "t@example.com")
	mustGit("config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit("add", "-A")
	mustGit("commit", "-q", "-m", "init")
	mustGit("remote", "add", "origin", "git@github.com:me/x.git")
	mustGit("tag", "v0.1.0")
	mustGit("tag", "v0.1.3")
	p := config.Project{Name: "x"}
	got, err := resolveReleaseTag(p, Options{Dir: dir, Retag: true, Bump: "patch"})
	if err != nil || got != "v0.1.3" {
		t.Fatalf("retag tag = %q, %v; want v0.1.3", got, err)
	}
	got, err = resolveReleaseTag(p, Options{Dir: dir, Bump: "patch"})
	if err != nil || got != "v0.1.4" {
		t.Fatalf("patch tag = %q, %v; want v0.1.4", got, err)
	}
	if _, err := resolveReleaseTag(p, Options{Dir: t.TempDir(), Retag: true}); err == nil || !strings.Contains(err.Error(), "no existing tag") {
		t.Fatalf("missing tag error = %v", err)
	}
}
