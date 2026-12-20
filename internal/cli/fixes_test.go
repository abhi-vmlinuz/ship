package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/release"
)

func TestScanAddRegistersProject(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	repo := filepath.Join(root, "r")
	os.MkdirAll(repo, 0o755)
	run(t, repo, "git", "init", "-q")
	run(t, repo, "git", "remote", "add", "origin", "git@github.com:me/r.git")
	os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/r\n"), 0o644)

	var out, errb bytes.Buffer
	if code := Run([]string{"scan", root, "--add"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	paths, _ := config.LoadRegistry()
	if len(paths) != 1 || paths[0] != repo {
		t.Fatalf("registry = %v", paths)
	}
}

func TestConfirm(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{{"y\n", true}, {"yes\n", true}, {"n\n", false}, {"\n", false}, {"", false}}
	for _, c := range cases {
		if got := confirm(strings.NewReader(c.in), io.Discard, "?"); got != c.want {
			t.Fatalf("%q -> %v", c.in, got)
		}
	}
}

func TestResolveTargetsFallsBackToAdapter(t *testing.T) {
	ad, _ := adapter.Get("go")
	ts, err := release.ResolveTargets(nil, nil, "", ad)
	if err != nil || len(ts) != 2 {
		t.Fatalf("%v %v", ts, err)
	}
}

func TestResolveTargetsPrefersFlag(t *testing.T) {
	ad, _ := adapter.Get("go")
	ts, err := release.ResolveTargets([]string{"linux/amd64"}, []string{"linux/arm64"}, "linux/arm64", ad)
	if err != nil || len(ts) != 1 || ts[0].Arch != "arm64" {
		t.Fatalf("%v %v", ts, err)
	}
}
