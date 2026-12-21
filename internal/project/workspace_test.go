package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestInitDetectsMixedWorkspace(t *testing.T) {
	dir := t.TempDir()
	// Go component with a cmd/ main package and a v-prefixed version var.
	goDir := filepath.Join(dir, "cli")
	os.MkdirAll(filepath.Join(goDir, "cmd"), 0o755)
	os.WriteFile(filepath.Join(goDir, "go.mod"), []byte("module example.com/cli\n\ngo 1.21\n"), 0o644)
	os.WriteFile(filepath.Join(goDir, "cmd", "main.go"), []byte("package main\n\nvar Version = \"v0.1.0\"\n\nfunc main() {}\n"), 0o644)
	// Rust component.
	rsDir := filepath.Join(dir, "agent")
	os.MkdirAll(rsDir, 0o755)
	os.WriteFile(filepath.Join(rsDir, "Cargo.toml"), []byte("[package]\nname = \"agent\"\nversion = \"0.1.0\"\n"), 0o644)

	if _, _, err := Init(InitOptions{Dir: dir}); err != nil {
		t.Fatal(err)
	}
	p, err := config.LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Build.Adapter != "multi" || len(p.Components) != 2 {
		t.Fatalf("adapter=%q components=%+v", p.Build.Adapter, p.Components)
	}
	if p.Components[0].Path != "agent" || p.Components[0].Adapter != "rust" {
		t.Fatalf("component[0] = %+v", p.Components[0])
	}
	if p.Components[1].Path != "cli" || p.Components[1].Adapter != "go" {
		t.Fatalf("component[1] = %+v", p.Components[1])
	}
	if len(p.Components[1].Bins) != 1 || !strings.HasPrefix(p.Components[1].Bins[0], "cli=") {
		t.Fatalf("bins = %v", p.Components[1].Bins)
	}
	var paths []string
	for _, vf := range p.Version.Files {
		paths = append(paths, vf.Path+" "+vf.Pattern)
	}
	if len(paths) != 2 {
		t.Fatalf("version files = %v", paths)
	}
	if !strings.Contains(paths[0], "agent/Cargo.toml") || !strings.Contains(paths[1], "cli/cmd/main.go") || !strings.Contains(paths[1], "{{tag}}") {
		t.Fatalf("version files = %v", paths)
	}
}
