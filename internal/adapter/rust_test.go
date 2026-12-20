package adapter

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRustDetect(t *testing.T) {
	d, a, ok := Detect("testdata/rustproj")
	if !ok || a.Name() != "rust" {
		t.Fatalf("ok=%v a=%v", ok, a)
	}
	if d.VersionSources[0].Path != "Cargo.toml" {
		t.Fatalf("sources = %+v", d.VersionSources)
	}
}

func TestRustTripleMapping(t *testing.T) {
	if got := rustTriple(Target{OS: "linux", Arch: "arm64"}); got != "aarch64-unknown-linux-gnu" {
		t.Fatalf("triple = %q", got)
	}
	if got := rustTriple(Target{OS: "linux", Arch: "amd64"}); got != "x86_64-unknown-linux-gnu" {
		t.Fatalf("triple = %q", got)
	}
}

func TestRustBuildHost(t *testing.T) {
	if _, err := exec.LookPath("cargo"); err != nil {
		t.Skip("cargo not installed")
	}
	dir := t.TempDir()
	copyDir(t, "testdata/rustproj", dir)
	p := config.Project{Name: "rustproj", Path: dir}
	a, _ := Get("rust")
	arts, err := a.Build(context.Background(), BuildRequest{
		Project: p, Target: hostTarget(), Version: "0.1.0", OutDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(arts[0].Path); err != nil {
		t.Fatal(err)
	}
}
