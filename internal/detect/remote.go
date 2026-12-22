package detect

import (
	"fmt"
	"strings"
)

// ParseRemote extracts forge, owner and repo from a git remote URL.
func ParseRemote(url string) (forge, owner, repo string, err error) {
	u := strings.TrimSuffix(strings.TrimSpace(url), ".git")
	var host, path string
	switch {
	case strings.Contains(u, "://"):
		rest := u[strings.Index(u, "://")+3:]
		host, path, _ = strings.Cut(rest, "/")
		if i := strings.Index(host, "@"); i >= 0 {
			host = host[i+1:]
		}
	case strings.Contains(u, "@") && strings.Contains(u, ":"):
		rest := u[strings.Index(u, "@")+1:]
		var ok bool
		host, path, ok = strings.Cut(rest, ":")
		if !ok {
			return "", "", "", fmt.Errorf("cannot parse remote %q", url)
		}
	default:
		return "", "", "", fmt.Errorf("cannot parse remote %q", url)
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if host == "" || len(parts) < 2 {
		return "", "", "", fmt.Errorf("cannot parse remote %q", url)
	}
	owner, repo = strings.Join(parts[:len(parts)-1], "/"), parts[len(parts)-1]
	switch {
	case strings.Contains(host, "github"):
		forge = "github"
	case strings.Contains(host, "gitlab"):
		forge = "gitlab"
	default:
		forge = host
	}
	return forge, owner, repo, nil
}
