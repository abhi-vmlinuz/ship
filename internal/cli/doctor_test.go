package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorReportsMissingTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var out, errb bytes.Buffer
	if code := Run([]string{"doctor"}, &out, &errb); code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, errb.String())
	}
	if !strings.Contains(out.String(), "git") || !strings.Contains(out.String(), "missing") {
		t.Fatalf("out = %q", out.String())
	}
}

func TestInitWritesProjectConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n"), 0o644)
	old, _ := os.Getwd()
	defer os.Chdir(old)
	os.Chdir(dir)
	var out, errb bytes.Buffer
	if code := Run([]string{"init"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d: %s", code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "ship.toml")); err != nil {
		t.Fatal(err)
	}
}
