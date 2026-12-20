package artifact

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
)

// Entry is one file in an archive: Source on disk, Name inside the archive.
type Entry struct {
	Source string
	Name   string
}

// Archive writes a gzipped tarball rooted at root with entries sorted by name.
func Archive(dest, root string, entries []Entry) error {
	sorted := append([]Entry(nil), entries...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })

	seen := map[string]bool{}
	for _, e := range sorted {
		if err := validName(e.Name); err != nil {
			return err
		}
		if seen[e.Name] {
			return fmt.Errorf("duplicate archive entry name %q", e.Name)
		}
		seen[e.Name] = true
	}

	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	closeAll := func() error {
		if err := tw.Close(); err != nil {
			return err
		}
		if err := gz.Close(); err != nil {
			return err
		}
		return f.Close()
	}

	if err := tw.WriteHeader(&tar.Header{Name: root + "/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
		closeAll()
		return err
	}
	for _, e := range sorted {
		info, err := os.Stat(e.Source)
		if err != nil {
			closeAll()
			return err
		}
		hdr := &tar.Header{
			Name: path.Join(root, e.Name), Mode: int64(info.Mode().Perm()),
			Size: info.Size(), ModTime: info.ModTime(), Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			closeAll()
			return err
		}
		in, err := os.Open(e.Source)
		if err != nil {
			closeAll()
			return err
		}
		_, err = io.Copy(tw, in)
		in.Close()
		if err != nil {
			closeAll()
			return err
		}
	}
	return closeAll()
}

func validName(name string) error {
	if name == "" || path.IsAbs(name) || strings.ContainsRune(name, '\\') {
		return fmt.Errorf("invalid archive entry name %q", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("invalid archive entry name %q", name)
		}
	}
	return nil
}
