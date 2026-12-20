package detect

import (
	"os/exec"
	"strings"
)

// State is the git state of a project directory.
type State struct {
	Forge  string
	Owner  string
	Name   string
	Remote string
	Tags   []string
	Branch string
	Dirty  bool
	Head   string
}

func Repo(dir string) (State, error) {
	var r State
	out, err := git(dir, "remote", "get-url", "origin")
	if err != nil {
		return r, err
	}
	r.Remote = strings.TrimSpace(out)
	r.Forge, r.Owner, r.Name, err = ParseRemote(r.Remote)
	if err != nil {
		return r, err
	}
	if out, err := git(dir, "tag", "--list"); err == nil {
		r.Tags = strings.Fields(out)
	}
	out, _ = git(dir, "branch", "--show-current")
	r.Branch = strings.TrimSpace(out)
	if out, err := git(dir, "status", "--porcelain"); err == nil {
		r.Dirty = strings.TrimSpace(out) != ""
	}
	out, _ = git(dir, "rev-parse", "--short", "HEAD")
	r.Head = strings.TrimSpace(out)
	return r, nil
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	b, err := cmd.Output()
	return string(b), err
}
