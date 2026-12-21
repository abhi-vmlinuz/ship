package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// FileEntry is one row inside the gdu-style filesystem picker.
type FileEntry struct {
	Name  string
	Path  string
	IsDir bool
	Size  int64
}

// FileBrowser is the modal directory navigator used for picking files (e.g.
// release notes file) directly from disk.
type FileBrowser struct {
	FieldKey string
	Dir      string
	Entries  []FileEntry
	Cursor   int
	Err      string
}

// NewFileBrowser opens a directory browser rooted at dir (falling back to cwd).
func NewFileBrowser(fieldKey, dir string) *FileBrowser {
	if dir == "" {
		dir, _ = os.Getwd()
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	fb := &FileBrowser{FieldKey: fieldKey}
	fb.Load(dir)
	return fb
}

// Load reads dir, placing /.. first, then directories alphabetically, then files.
func (fb *FileBrowser) Load(dir string) {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	fb.Dir = dir
	fb.Cursor = 0
	fb.Err = ""
	fb.Entries = nil

	parent := filepath.Dir(dir)
	if parent != dir {
		fb.Entries = append(fb.Entries, FileEntry{Name: "..", Path: parent, IsDir: true})
	}

	items, err := os.ReadDir(dir)
	if err != nil {
		fb.Err = err.Error()
		return
	}
	var dirs, files []FileEntry
	for _, it := range items {
		full := filepath.Join(dir, it.Name())
		if it.IsDir() {
			dirs = append(dirs, FileEntry{Name: it.Name(), Path: full, IsDir: true})
		} else {
			var sz int64
			if info, ierr := it.Info(); ierr == nil {
				sz = info.Size()
			}
			files = append(files, FileEntry{Name: it.Name(), Path: full, Size: sz})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name < dirs[j].Name })
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	fb.Entries = append(fb.Entries, dirs...)
	fb.Entries = append(fb.Entries, files...)
}

func fmtHumanSize(n int64) string {
	b := float64(n)
	switch {
	case b >= 1024*1024*1024:
		return fmt.Sprintf("%5.1f GiB", b/(1024*1024*1024))
	case b >= 1024*1024:
		return fmt.Sprintf("%5.1f MiB", b/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%5.1f KiB", b/1024)
	default:
		return fmt.Sprintf("%5d B  ", n)
	}
}
