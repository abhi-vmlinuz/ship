package pipeline

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/provider"
)

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	runGit("init", "-q")
	runGit("config", "user.email", "t@example.com")
	runGit("config", "user.name", "t")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "init")
	return dir
}

type badAuth struct{ provider.Provider }

func (badAuth) AuthStatus(context.Context) error { return errors.New("no auth") }

func TestPreflightRefusesBadAuth(t *testing.T) {
	repo := initRepo(t)
	rc := &Context{Project: config.Project{Path: repo}, Tag: "v9.9.9", Provider: badAuth{}}
	if err := PreflightStep().Run(context.Background(), rc); err == nil {
		t.Fatal("want error")
	}
}

func TestPreflightRejectsUnsupportedTarget(t *testing.T) {
	repo := initRepo(t)
	rc := &Context{
		Project: config.Project{Path: repo, Build: config.ProjectBuild{Adapter: "go"}},
		Tag:     "v9.9.9",
		Targets: []adapter.Target{{OS: "windows", Arch: "amd64"}},
	}
	if err := PreflightStep().Run(context.Background(), rc); err == nil {
		t.Fatal("want error")
	}
}
