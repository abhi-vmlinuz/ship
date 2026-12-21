package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestInitWritesPackageFormats(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n"), 0o644)
	_, _, err := Init(InitOptions{Dir: dir, Formats: []string{"deb", "rpm", "deb"}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := config.LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(p.Package.Formats, ","); got != "tar.gz,deb,rpm" {
		t.Fatalf("formats = %q", got)
	}
}

func TestInitDefaultsToTarballOnly(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n"), 0o644)
	if _, _, err := Init(InitOptions{Dir: dir}); err != nil {
		t.Fatal(err)
	}
	p, _ := config.LoadProject(dir)
	if got := strings.Join(p.Package.EffectiveFormats(), ","); got != "tar.gz" {
		t.Fatalf("formats = %q", got)
	}
}

func TestInitRefusesExistingConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ship.toml"), []byte("name = \"x\"\n"), 0o644)
	if _, _, err := Init(InitOptions{Dir: dir}); err == nil {
		t.Fatal("want error")
	}
}
