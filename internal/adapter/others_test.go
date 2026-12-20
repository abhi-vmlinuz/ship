package adapter

import (
	"context"
	"os"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestNodeDetect(t *testing.T) {
	d, a, ok := Detect("testdata/nodeproj")
	if !ok || a.Name() != "node" {
		t.Fatalf("ok=%v a=%v", ok, a)
	}
	if d.VersionSources[0].Path != "package.json" {
		t.Fatalf("sources = %+v", d.VersionSources)
	}
}

func TestPythonDetect(t *testing.T) {
	_, a, ok := Detect("testdata/pyproj")
	if !ok || a.Name() != "python" {
		t.Fatalf("ok=%v a=%v", ok, a)
	}
}

func TestShellDetect(t *testing.T) {
	_, a, ok := Detect("testdata/shellproj")
	if !ok || a.Name() != "shell" {
		t.Fatalf("ok=%v a=%v", ok, a)
	}
}

func TestGenericBuildRunsCommand(t *testing.T) {
	out := t.TempDir()
	p := config.Project{Name: "g", Path: t.TempDir(), Build: config.ProjectBuild{
		Command: `printf '#!/bin/sh\necho hi\n' > "$OUT_DIR/g" && chmod +x "$OUT_DIR/g"`,
	}}
	a, _ := Get("generic")
	arts, err := a.Build(context.Background(), BuildRequest{
		Project: p, Target: Target{OS: "linux", Arch: "amd64"}, Version: "1.0.0", OutDir: out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if arts[0].Name != "g" {
		t.Fatalf("arts = %+v", arts)
	}
	if fi, err := os.Stat(arts[0].Path); err != nil || fi.Mode()&0o111 == 0 {
		t.Fatalf("artifact not executable: %v %v", fi, err)
	}
}
