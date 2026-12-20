package notes

import (
	"fmt"
	"os/exec"
	"strings"
)

var groups = []struct{ prefix, title string }{
	{"feat", "Features"},
	{"fix", "Fixes"},
	{"perf", "Performance"},
	{"refactor", "Refactoring"},
	{"docs", "Docs"},
}

// Generate builds markdown release notes from commits between fromTag and toRef.
// With an empty fromTag it uses the whole history.
func Generate(dir, fromTag, toRef string) (string, error) {
	rng := toRef
	if fromTag != "" {
		rng = fromTag + ".." + toRef
	}
	cmd := exec.Command("git", "log", "--pretty=format:%s", rng)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git log: %w", err)
	}
	items := map[string][]string{}
	var order []string
	var others []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		prefix, subject, ok := strings.Cut(line, ":")
		prefix = strings.TrimSuffix(strings.TrimSpace(prefix), "!")
		if i := strings.Index(prefix, "("); i >= 0 {
			prefix = prefix[:i]
		}
		matched := false
		for _, g := range groups {
			if prefix == g.prefix {
				if _, seen := items[g.title]; !seen {
					order = append(order, g.title)
				}
				items[g.title] = append(items[g.title], strings.TrimSpace(subject))
				matched = true
				break
			}
		}
		if !ok || !matched {
			others = append(others, line)
		}
	}
	var b strings.Builder
	b.WriteString("## What changed\n\n")
	if len(order) == 0 {
		b.WriteString("### Other\n")
		for _, o := range others {
			fmt.Fprintf(&b, "- %s\n", o)
		}
	} else {
		for _, title := range order {
			fmt.Fprintf(&b, "### %s\n", title)
			for _, it := range items[title] {
				fmt.Fprintf(&b, "- %s\n", it)
			}
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}
