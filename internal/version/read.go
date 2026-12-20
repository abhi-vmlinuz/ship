package version

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

func patternToRegexp(pattern string) *regexp.Regexp {
	parts := strings.Split(pattern, "{{version}}")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	return regexp.MustCompile(strings.Join(parts, "([0-9A-Za-z.+_-]+)"))
}

// Read returns the version matched by pattern, which must match exactly once.
func Read(path, pattern string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	ms := patternToRegexp(pattern).FindAllStringSubmatch(string(b), -1)
	if len(ms) != 1 {
		return "", fmt.Errorf("%s: pattern matched %d times, want exactly 1", path, len(ms))
	}
	return ms[0][1], nil
}
