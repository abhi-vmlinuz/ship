// Package pkgbuild wraps a built binary in installable package formats:
// deb and xbps are written directly, rpm is produced by rpmbuild.
package pkgbuild

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	Extras      []InstallFile
	Scripts     Scripts
	Group       string
	User        string
}

// InstallFile is an extra file installed by a package (completions, man page,
// configured payload). Path is relative to the filesystem root, e.g.
// usr/share/man/man1/ship.1.
type InstallFile struct {
	Path   string
	Data   []byte
	Mode   int64
	Config bool
}

// Scripts holds the maintainer script bodies for each native package format.
// deb uses Preinst/Postinst/Prerm/Postrm, rpm uses Pre/Post/Preun/Postun and
// xbps uses Install/Remove.
type Scripts struct {
	Preinst  []byte
	Postinst []byte
	Prerm    []byte
	Postrm   []byte

	Pre    []byte
	Post   []byte
	Preun  []byte
	Postun []byte

	Install []byte
	Remove  []byte
}

// DiscoverExtras finds conventional completion scripts and a man page for name
// in projectDir and maps them to their standard system install paths.
func DiscoverExtras(projectDir, name string) ([]InstallFile, error) {
	candidates := []struct {
		src, dst string
		mode     int64
	}{
		{filepath.Join(projectDir, "completions", name+".bash"), "usr/share/bash-completion/completions/" + name, 0o644},
		{filepath.Join(projectDir, "completions", name+".fish"), "usr/share/fish/vendor_completions.d/" + name + ".fish", 0o644},
		{filepath.Join(projectDir, "completions", name+".zsh"), "usr/share/zsh/site-functions/_" + name, 0o644},
		{filepath.Join(projectDir, "completions", "_"+name), "usr/share/zsh/site-functions/_" + name, 0o644},
		{filepath.Join(projectDir, "man", name+".1"), "usr/share/man/man1/" + name + ".1", 0o644},
	}
	var out []InstallFile
	seen := map[string]bool{}
	for _, c := range candidates {
		if seen[c.dst] {
			continue
		}
		b, err := os.ReadFile(c.src)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		seen[c.dst] = true
		out = append(out, InstallFile{Path: c.dst, Data: b, Mode: c.mode})
	}
	return out, nil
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

// PackageVersion converts a semver release version into a version string
// accepted by deb, rpm and xbps. A semver prerelease ("0.1.3-beta.1") becomes
// "0.1.3~beta.1" so it sorts before the final "0.1.3" and never puts a hyphen
// in the RPM Version field. Build metadata ("+...") is dropped because it is
// not part of package ordering.
func PackageVersion(version string) string {
	v := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if v == "" {
		return v
	}
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	i := strings.IndexByte(v, '-')
	if i < 0 {
		return v
	}
	core, pre := v[:i], v[i+1:]
	if pre == "" {
		return core
	}
	pre = strings.ReplaceAll(pre, "-", "~")
	return core + "~" + pre
}

// Build writes the package and returns its path.
func Build(format string, in Input) (string, error) {
	if err := validateInput(in); err != nil {
		return "", err
	}
	in.Version = PackageVersion(in.Version)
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
