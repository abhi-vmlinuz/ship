package version

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadExactlyOneMatch(t *testing.T) {
	f := filepath.Join(t.TempDir(), "v.go")
	os.WriteFile(f, []byte("const Version = \"1.2.3\"\n"), 0o644)
	got, err := Read(f, `const Version = "{{version}}"`)
	if err != nil || got != "1.2.3" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestReadNoMatchFails(t *testing.T) {
	f := filepath.Join(t.TempDir(), "v.go")
	os.WriteFile(f, []byte("package x\n"), 0o644)
	if _, err := Read(f, `const Version = "{{version}}"`); err == nil {
		t.Fatal("want error")
	}
}
