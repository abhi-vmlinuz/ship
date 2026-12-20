package version

import (
	"fmt"
	"os"
	"strings"
)

// Bump rewrites the single occurrence of pattern in path with newVersion.
func Bump(path, pattern, newVersion string) error { return BumpIn(path, "", pattern, newVersion) }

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
	rendered := strings.ReplaceAll(pattern, "{{version}}", newVersion)
	ms, me := start+locs[0][0], start+locs[0][1]
	out := s[:ms] + rendered + s[me:]
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(out), info.Mode())
}
