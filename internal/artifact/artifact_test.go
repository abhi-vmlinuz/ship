package artifact

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func tarNames(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		names = append(names, h.Name)
	}
	return names
}

func TestArchiveLayout(t *testing.T) {
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "tq"), []byte("bin"), 0o755)
	os.WriteFile(filepath.Join(src, "tq.1"), []byte("man"), 0o644)
	dest := filepath.Join(t.TempDir(), "tquery_0.1.4_linux_amd64.tar.gz")
	err := Archive(dest, "tquery_0.1.4_linux_amd64", []Entry{
		{Source: filepath.Join(src, "tq"), Name: "tq"},
		{Source: filepath.Join(src, "tq.1"), Name: "man/tq.1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	names := tarNames(t, dest)
	want := []string{"tquery_0.1.4_linux_amd64/", "tquery_0.1.4_linux_amd64/man/tq.1", "tquery_0.1.4_linux_amd64/tq"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %v", names)
	}
}

func TestArchiveRejectsEscapingNames(t *testing.T) {
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "x"), []byte("x"), 0o644)
	for _, name := range []string{"../x", "/abs/x"} {
		if err := Archive(filepath.Join(t.TempDir(), "a.tar.gz"), "root", []Entry{{Source: filepath.Join(src, "x"), Name: name}}); err == nil {
			t.Fatalf("want error for %q", name)
		}
	}
}

func TestChecksumsSorted(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "b"), []byte("b"), 0o644)
	os.WriteFile(filepath.Join(dir, "a"), []byte("a"), 0o644)
	out, err := Checksums([]string{filepath.Join(dir, "b"), filepath.Join(dir, "a")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb  a\n") {
		t.Fatalf("out = %q", out)
	}
}
