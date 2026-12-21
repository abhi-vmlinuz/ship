package version

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTagPlaceholderAddsV(t *testing.T) {
	f := filepath.Join(t.TempDir(), "v.go")
	os.WriteFile(f, []byte("var Version = \"v0.1.0\"\n"), 0o644)
	if err := Bump(f, `var Version = "{{tag}}"`, "0.2.0"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(f)
	if string(got) != "var Version = \"v0.2.0\"\n" {
		t.Fatalf("got %q", got)
	}
	if v, err := Read(f, `var Version = "{{tag}}"`); err != nil || v != "v0.2.0" {
		t.Fatalf("read = %q, %v", v, err)
	}
}
