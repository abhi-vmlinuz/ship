package adapter

import (
	"context"
	"fmt"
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
