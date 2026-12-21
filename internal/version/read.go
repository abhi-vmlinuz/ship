package version

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

var placeholderRE = regexp.MustCompile(`\{\{(?:version|tag)\}\}`)

func patternToRegexp(pattern string) *regexp.Regexp {
	parts := placeholderRE.Split(pattern, -1)
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	return regexp.MustCompile(strings.Join(parts, "([0-9A-Za-z.+_-]+)"))
}

// sectionBounds returns the byte range of [section]'s body; whole file when empty.
func sectionBounds(s, section string) (int, int, error) {
	if section == "" {
		return 0, len(s), nil
	}
	header := "[" + section + "]"
	i := strings.Index(s, header)
	if i < 0 {
		return 0, 0, fmt.Errorf("section [%s] not found", section)
	}
	start := i + len(header)
	end := len(s)
	if j := strings.Index(s[start:], "\n["); j >= 0 {
		end = start + j
	}
	return start, end, nil
}

// Read returns the version matched by pattern, which must match exactly once.
func Read(path, pattern string) (string, error) { return ReadIn(path, "", pattern) }

func ReadIn(path, section, pattern string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	s := string(b)
	start, end, err := sectionBounds(s, section)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	ms := patternToRegexp(pattern).FindAllStringSubmatch(s[start:end], -1)
	if len(ms) != 1 {
		return "", fmt.Errorf("%s: pattern matched %d times, want exactly 1", path, len(ms))
	}
	return ms[0][1], nil
}
