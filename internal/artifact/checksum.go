package artifact

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Checksums returns "sha256  name" lines sorted by file name.
func Checksums(paths []string) ([]byte, error) {
	type row struct{ name, sum string }
	rows := make([]row, 0, len(paths))
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return nil, err
		}
		rows = append(rows, row{filepath.Base(p), fmt.Sprintf("%x", h.Sum(nil))})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "%s  %s\n", r.sum, r.name)
	}
	return []byte(b.String()), nil
}
