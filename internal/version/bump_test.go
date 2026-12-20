package version

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBumpExactlyOneMatch(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "v.go")
	os.WriteFile(f, []byte("const Version = \"0.1.0\"\n"), 0o644)
	if err := Bump(f, `const Version = "{{version}}"`, "0.2.0"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(f)
	if string(got) != "const Version = \"0.2.0\"\n" {
		t.Fatalf("got %q", got)
	}
}

func TestBumpZeroMatchesFails(t *testing.T) {
	f := filepath.Join(t.TempDir(), "v.go")
	os.WriteFile(f, []byte("package x\n"), 0o644)
	if err := Bump(f, `const Version = "{{version}}"`, "1.0.0"); err == nil {
		t.Fatal("want error")
	}
}

func TestBumpManyMatchesFails(t *testing.T) {
	f := filepath.Join(t.TempDir(), "v.go")
	os.WriteFile(f, []byte("const Version = \"1\"\nconst Version = \"1\"\n"), 0o644)
	if err := Bump(f, `const Version = "{{version}}"`, "2.0.0"); err == nil {
		t.Fatal("want error")
	}
}
