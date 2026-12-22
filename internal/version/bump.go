package version

import (
	"fmt"
	"os"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/fileutil"
)

// Bump rewrites the single occurrence of pattern in path with newVersion.
func Bump(path, pattern, newVersion string) error { return BumpIn(path, "", pattern, newVersion) }

// Render fills {{version}} without the leading v and {{tag}} with it.
func Render(pattern, newVersion string) string {
	tag := "v" + strings.TrimPrefix(newVersion, "v")
	out := strings.ReplaceAll(pattern, "{{tag}}", tag)
	return strings.ReplaceAll(out, "{{version}}", strings.TrimPrefix(newVersion, "v"))
}

// BumpIn is Bump restricted to one [section] of the file.
func BumpIn(path, section, pattern, newVersion string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s := string(b)
	start, end, err := sectionBounds(s, section)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	locs := patternToRegexp(pattern).FindAllStringIndex(s[start:end], -1)
	if len(locs) != 1 {
		return fmt.Errorf("%s: pattern matched %d times, want exactly 1", path, len(locs))
	}
	ms, me := start+locs[0][0], start+locs[0][1]
	rendered := Render(pattern, newVersion)
	out := s[:ms] + rendered + s[me:]
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return fileutil.WriteFile(path, []byte(out), info.Mode().Perm())
}
