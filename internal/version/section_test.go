package version

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBumpInSectionOnlyTouchesSection(t *testing.T) {
	f := filepath.Join(t.TempDir(), "Cargo.toml")
	os.WriteFile(f, []byte("[package]\nname = \"x\"\nversion = \"0.1.0\"\n\n[dependencies]\nserde = { version = \"1.0\" }\n"), 0o644)
	if err := BumpIn(f, "package", `version = "{{version}}"`, "0.2.0"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(f)
	if !strings.Contains(string(got), `version = "0.2.0"`) || !strings.Contains(string(got), `version = "1.0"`) {
		t.Fatalf("got %q", got)
	}
	v, err := ReadIn(f, "package", `version = "{{version}}"`)
	if err != nil || v != "0.2.0" {
		t.Fatalf("%q %v", v, err)
	}
}

func TestReadInMissingSectionFails(t *testing.T) {
	f := filepath.Join(t.TempDir(), "Cargo.toml")
	os.WriteFile(f, []byte("[dependencies]\n"), 0o644)
	if _, err := ReadIn(f, "package", `version = "{{version}}"`); err == nil {
		t.Fatal("want error")
	}
}
