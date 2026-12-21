package adapter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

// Target is a canonical os/arch pair, e.g. linux/amd64.
type Target struct {
	OS   string
	Arch string
}

func (t Target) String() string { return t.OS + "/" + t.Arch }

func ParseTarget(s string) (Target, error) {
	osName, arch, ok := strings.Cut(s, "/")
	if !ok || osName == "" || arch == "" {
		return Target{}, fmt.Errorf("invalid target %q, want os/arch", s)
	}
	return Target{OS: osName, Arch: arch}, nil
}

type VersionKind string

const (
	VersionRegex   VersionKind = "regex"
	VersionLDFlags VersionKind = "ldflags"
	VersionCommand VersionKind = "command"
)

// VersionSource is one place a project's version lives.
type VersionSource struct {
	Kind    VersionKind
	Path    string
	Pattern string
	Section string
	Command string
}

type Artifact struct {
	Path string
	Name string
}

// Detection is what an adapter found in a directory.
type Detection struct {
	Adapter        string
	Language       string
	VersionSources []VersionSource
	Payload        []string
	Bins           []string
	Warnings       []string
}

type BuildRequest struct {
	Project config.Project
	Target  Target
	Version string
	OutDir  string
}

// TargetValidator is implemented by adapters that can check a target
// against what this machine can actually build.
type TargetValidator interface {
	ValidateTarget(Target) error
}

type Adapter interface {
	Name() string
	Detect(dir string) (*Detection, bool)
	DefaultTargets() []Target
	Build(ctx context.Context, req BuildRequest) ([]Artifact, error)
}

var (
	registry []Adapter
	fallback []Adapter
)

func Register(a Adapter) { registry = append(registry, a) }

// RegisterFallback registers an adapter that is only tried when no other matches.
func RegisterFallback(a Adapter) { fallback = append(fallback, a) }

// Detect returns the first adapter that recognizes dir, fallbacks last.
func Detect(dir string) (*Detection, Adapter, bool) {
	for _, list := range [][]Adapter{registry, fallback} {
		for _, a := range list {
			if d, ok := a.Detect(dir); ok {
				return d, a, true
			}
		}
	}
	return nil, nil, false
}

// ComponentDetection is one buildable unit found in a subdirectory.
type ComponentDetection struct {
	Path      string
	Detection *Detection
	Adapter   Adapter
}

// HasManifest reports whether dir looks like a single-language project root.
func HasManifest(dir string) bool {
	for _, f := range []string{"go.mod", "Cargo.toml", "package.json", "pyproject.toml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return true
		}
	}
	return false
}

var workspaceSkip = map[string]bool{
	"vendor": true, "node_modules": true, "target": true, "dist": true,
	"testdata": true, ".git": true,
}

// DetectComponent finds a manifest-backed adapter in dir, ignoring the shell
// and generic fallbacks.
func DetectComponent(dir string) (*Detection, Adapter, bool) {
	for _, a := range registry {
		if a.Name() == "shell" {
			continue
		}
		if d, ok := a.Detect(dir); ok {
			return d, a, true
		}
	}
	return nil, nil, false
}

// DetectWorkspace scans immediate subdirectories of root for manifest-backed
// components, used when the repo root itself has no language manifest.
func DetectWorkspace(root string) []ComponentDetection {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []ComponentDetection
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") || workspaceSkip[name] {
			continue
		}
		d, a, ok := DetectComponent(filepath.Join(root, name))
		if !ok {
			continue
		}
		out = append(out, ComponentDetection{Path: name, Detection: d, Adapter: a})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func Get(name string) (Adapter, bool) {
	for _, list := range [][]Adapter{registry, fallback} {
		for _, a := range list {
			if a.Name() == name {
				return a, true
			}
		}
	}
	return nil, false
}
