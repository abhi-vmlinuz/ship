package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestStatusUsesProviderForGitLab(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "glab.log")
	if err := os.WriteFile(filepath.Join(bin, "glab"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$GLAB_LOG\"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("GLAB_LOG", log)

	repo := initRepo(t)
	run(t, repo, "git", "remote", "add", "origin", "git@gitlab.com:group/sub/demo.git")
	run(t, repo, "git", "tag", "v0.1.0")
	if err := config.SaveProject(repo, config.Project{Name: "demo", Forge: "gitlab", Owner: "group/sub", Repo: "demo"}); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := Run([]string{"status", repo, "--json"}, &out, &errb); code != 0 {
		t.Fatalf("status exit = %d stderr = %q", code, errb.String())
	}
	if !strings.Contains(out.String(), `"release":"yes"`) {
		t.Fatalf("status output = %s", out.String())
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "release view v0.1.0 --repo group/sub/demo") {
		t.Fatalf("glab log = %q", b)
	}
}
