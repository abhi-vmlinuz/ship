package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestBuildStepComponents(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	os.MkdirAll(filepath.Join(root, "b"), 0o755)
	rc := &Context{
		Project: config.Project{
			Name: "multi", Path: root,
			Components: []config.Component{
				{Name: "a", Path: "a", Adapter: "generic", Command: `printf '#!/bin/sh\necho a\n' > "$OUT_DIR/a" && chmod +x "$OUT_DIR/a"`},
				{Name: "b", Path: "b", Adapter: "generic", Command: `printf '#!/bin/sh\necho b\n' > "$OUT_DIR/b" && chmod +x "$OUT_DIR/b"`},
			},
		},
		Targets: []adapter.Target{{OS: "linux", Arch: "amd64"}},
		WorkDir: t.TempDir(), Version: "1.0.0",
	}
	if err := BuildStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	arts := rc.Artifacts["linux/amd64"]
	if len(arts) != 2 || arts[0].Name != "a" || arts[1].Name != "b" {
		t.Fatalf("arts = %+v", arts)
	}
}

func TestPackageStepFlatNames(t *testing.T) {
	work := t.TempDir()
	binDir := t.TempDir()
	os.WriteFile(filepath.Join(binDir, "x"), []byte("x"), 0o755)
	rc := &Context{
		Project:   config.Project{Name: "p", Path: t.TempDir(), Build: config.ProjectBuild{Asset: "flat"}},
		Version:   "0.2.0",
		Targets:   []adapter.Target{{OS: "linux", Arch: "amd64"}, {OS: "linux", Arch: "arm64"}},
		Artifacts: map[string][]adapter.Artifact{"linux/amd64": {{Path: filepath.Join(binDir, "x"), Name: "x"}}, "linux/arm64": {{Path: filepath.Join(binDir, "x"), Name: "x"}}},
		WorkDir:   work,
	}
	if err := PackageStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if len(rc.Assets) != 2 {
		t.Fatalf("assets = %v", rc.Assets)
	}
	for _, want := range []string{"x-linux-amd64", "x-linux-arm64"} {
		p := filepath.Join(work, want)
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("missing %s: %v", want, err)
		}
		if fi.Mode()&0o111 == 0 {
			t.Fatalf("%s not executable", want)
		}
	}
	for _, a := range rc.Assets {
		if strings.HasSuffix(a, ".tar.gz") {
			t.Fatalf("flat mode made a tarball: %v", rc.Assets)
		}
	}
}
