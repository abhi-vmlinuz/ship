package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestAddMergesMissingFields(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	run(t, repo, "git", "init", "-q")
	run(t, repo, "git", "remote", "add", "origin", "git@github.com:me/x.git")
	os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/x\n"), 0o644)
	if err := config.SaveProject(repo, config.Project{Name: "x"}); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := Run([]string{"add", repo}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d: %s", code, errb.String())
	}
	p, err := config.LoadProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	if p.Forge != "github" || p.Owner != "me" || p.Repo != "x" {
		t.Fatalf("p = %+v", p)
	}
}
