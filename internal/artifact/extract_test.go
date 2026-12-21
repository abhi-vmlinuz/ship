package artifact

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractRoundTrip(t *testing.T) {
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "bin"), []byte("bin"), 0o755)
	os.WriteFile(filepath.Join(src, "man.1"), []byte("man"), 0o644)
	dest := filepath.Join(t.TempDir(), "a.tar.gz")
	if err := Archive(dest, "root", []Entry{
		{Source: filepath.Join(src, "bin"), Name: "tool"},
		{Source: filepath.Join(src, "man.1"), Name: "man/tool.1"},
	}); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	names, err := Extract(out, dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 {
		t.Fatalf("names = %v", names)
	}
	b, err := os.ReadFile(filepath.Join(out, "root", "tool"))
	if err != nil || string(b) != "bin" {
		t.Fatalf("%q %v", b, err)
	}
	fi, _ := os.Stat(filepath.Join(out, "root", "tool"))
	if fi.Mode()&0o111 == 0 {
		t.Fatal("executable bit lost")
	}
}

func TestExtractRejectsEscape(t *testing.T) {
	// hand-built archive with a ../ entry
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "x"), []byte("x"), 0o644)
	dest := filepath.Join(t.TempDir(), "a.tar.gz")
	// Archive rejects the name, so build the tar directly
	writeEvilTar(t, dest)
	if _, err := Extract(t.TempDir(), dest); err == nil {
		t.Fatal("want error for escaping entry")
	}
}

// writeEvilTar hand-writes an archive containing ../escape.
func writeEvilTar(t *testing.T, dest string) {
	t.Helper()
	f, err := os.Create(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	body := []byte("x")
	if err := tw.WriteHeader(&tar.Header{Name: "../escape", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}
