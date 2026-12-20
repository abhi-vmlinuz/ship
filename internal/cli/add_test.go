package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func run(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v: %s", name, err, out)
	}
}

func TestAddRegistersProject(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	repo := t.TempDir()
	run(t, repo, "git", "init", "-q")
	run(t, repo, "git", "remote", "add", "origin", "git@github.com:me/x.git")
	os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/x\n"), 0o644)

	var out, errb bytes.Buffer
	if code := Run([]string{"add", repo}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	paths, _ := config.LoadRegistry()
	if len(paths) != 1 || paths[0] != repo {
		t.Fatalf("registry = %v", paths)
	}
	if _, err := os.Stat(filepath.Join(repo, "ship.toml")); err != nil {
		t.Fatal(err)
	}
}
