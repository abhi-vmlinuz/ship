package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestVersionSetRewritesFiles(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "v.go"), []byte("const Version = \"1.0.0\"\n"), 0o644)
	err := config.SaveProject(dir, config.Project{
		Name:    "x",
		Version: config.ProjectVersion{Files: []config.VersionFile{{Path: "v.go", Pattern: `const Version = "{{version}}"`}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := Run([]string{"version", dir, "set", "2.0.0"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	b, _ := os.ReadFile(filepath.Join(dir, "v.go"))
	if string(b) != "const Version = \"2.0.0\"\n" {
		t.Fatalf("got %q", b)
	}
}
