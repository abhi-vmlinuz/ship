package version

import (
	"fmt"
	"os"
	"strings"
)

// Bump rewrites the single occurrence of pattern in path with newVersion.
func Bump(path, pattern, newVersion string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	locs := patternToRegexp(pattern).FindAllStringIndex(string(b), -1)
	if len(locs) != 1 {
		return fmt.Errorf("%s: pattern matched %d times, want exactly 1", path, len(locs))
	}
	rendered := strings.ReplaceAll(pattern, "{{version}}", newVersion)
	out := string(b[:locs[0][0]]) + rendered + string(b[locs[0][1]:])
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(out), info.Mode())
}
