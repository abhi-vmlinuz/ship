// Package pkgbuild wraps a built binary in installable package formats:
// deb and xbps are written directly, rpm is produced by rpmbuild.
package pkgbuild

import (
	"fmt"
	"os/exec"
)

// Input is one binary to package for one target.
type Input struct {
	Name        string
	Version     string
	Arch        string // canonical: amd64 or arm64
	BinaryPath  string
	OutDir      string
	Maintainer  string
	Description string
	License     string
	Homepage    string
}

// Formats are the supported package formats besides the tarball.
var Formats = []string{"deb", "rpm", "xbps"}

// Supported reports whether ship can build the format.
func Supported(format string) bool {
	for _, f := range Formats {
		if f == format {
			return true
		}
	}
	return false
}

// Tool returns the external command a format needs, "" when ship builds it itself.
func Tool(format string) string {
	if format == "rpm" {
		return "rpmbuild"
	}
	return ""
}

// Arch returns the format's name for a canonical architecture.
func Arch(format, arch string) (string, error) {
	switch format {
	case "deb":
		if a, ok := debArch[arch]; ok {
			return a, nil
		}
	case "rpm", "xbps":
		if a, ok := rpmArch[arch]; ok {
			return a, nil
		}
	}
	return "", fmt.Errorf("%s: unsupported arch %q", format, arch)
}

var (
	debArch = map[string]string{"amd64": "amd64", "arm64": "arm64"}
	rpmArch = map[string]string{"amd64": "x86_64", "arm64": "aarch64"}
)

// SkipError means a package cannot be built on this machine, e.g. an rpm
// for another architecture; callers warn and continue.
type SkipError struct{ Reason string }

func (e *SkipError) Error() string { return e.Reason }

// Build writes the package and returns its path.
func Build(format string, in Input) (string, error) {
	switch format {
	case "deb":
		return buildDeb(in)
	case "xbps":
		return buildXbps(in)
	case "rpm":
		return buildRPM(in)
	}
	return "", fmt.Errorf("unsupported package format %q", format)
}

func (in Input) maintainer() string {
	if in.Maintainer != "" {
		return in.Maintainer
	}
	return "unknown <unknown@example.com>"
}

func (in Input) description() string {
	if in.Description != "" {
		return in.Description
	}
	return in.Name
}

func (in Input) license() string {
	if in.License != "" {
		return in.License
	}
	return "Proprietary"
}

func hasTool(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
