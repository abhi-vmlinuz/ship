package adapter

import (
	"context"
	"debug/elf"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestParseTarget(t *testing.T) {
	tg, err := ParseTarget("linux/amd64")
	if err != nil || tg != (Target{OS: "linux", Arch: "amd64"}) {
		t.Fatalf("%v %v", tg, err)
	}
	if _, err := ParseTarget("linux"); err == nil {
		t.Fatal("want error")
	}
}

func TestGoDetect(t *testing.T) {
	d, a, ok := Detect("testdata/goproj")
	if !ok || a.Name() != "go" {
		t.Fatalf("ok=%v adapter=%v", ok, a)
	}
	if d.Language != "go" {
		t.Fatalf("language = %q", d.Language)
	}
	if len(d.Bins) != 1 {
		t.Fatalf("bins = %v", d.Bins)
	}
	if len(d.VersionSources) != 1 || !strings.Contains(d.VersionSources[0].Pattern, "{{version}}") {
		t.Fatalf("version sources = %+v", d.VersionSources)
	}
	if strings.HasPrefix(d.VersionSources[0].Pattern, "\\n") {
		t.Fatalf("pattern captures a leading newline: %q", d.VersionSources[0].Pattern)
	}
}

func TestGoDetectSkipsTestdata(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/y\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "testdata", "z"), 0o755)
	os.WriteFile(filepath.Join(dir, "testdata", "z", "version.go"), []byte("package z\n\nconst Version = \"9.9.9\"\n"), 0o644)
	d, _, ok := Detect(dir)
	if !ok {
		t.Fatal("not detected")
	}
	if len(d.VersionSources) != 0 {
		t.Fatalf("sources = %+v", d.VersionSources)
	}
}

func TestGoBuildCrossCompiles(t *testing.T) {
	p := config.Project{Name: "hello", Path: "testdata/goproj", Build: config.ProjectBuild{Bins: []string{"hello=."}}}
	a, _ := Get("go")
	arts, err := a.Build(context.Background(), BuildRequest{
		Project: p, Target: Target{OS: "linux", Arch: "arm64"}, Version: "1.2.3", OutDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(arts[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ef, err := elf.NewFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if ef.Machine != elf.EM_AARCH64 {
		t.Fatalf("machine = %v", ef.Machine)
	}
}
