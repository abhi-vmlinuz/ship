package artifact

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveRejectsDuplicateNames(t *testing.T) {
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "a"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(src, "b"), []byte("b"), 0o644)
	err := Archive(filepath.Join(t.TempDir(), "x.tar.gz"), "root", []Entry{
		{Source: filepath.Join(src, "a"), Name: "same"},
		{Source: filepath.Join(src, "b"), Name: "same"},
	})
	if err == nil {
		t.Fatal("want duplicate name error")
	}
}
