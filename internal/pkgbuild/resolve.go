package pkgbuild

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

// FileSpec describes one configured native package payload file or directory.
type FileSpec struct {
	Source string
	Path   string
	Mode   string
	Config bool
}

// ScriptSpec names maintainer script files relative to the project root.
type ScriptSpec struct {
	Preinst  string
	Postinst string
	Prerm    string
	Postrm   string
	Pre      string
	Post     string
	Preun    string
	Postun   string
	Install  string
	Remove   string
}

// PackageSpec is the repo-level native package payload configuration.
type PackageSpec struct {
	Files   []FileSpec
	Scripts ScriptSpec
	Group   string
	User    string
}

// ResolvedPackage is the concrete payload and script set for one binary.
type ResolvedPackage struct {
	Extras  []InstallFile
	Scripts Scripts
	Group   string
	User    string
}

// SpecFromConfig converts a project's [package] section into a PackageSpec.
func SpecFromConfig(p config.ProjectPackage) PackageSpec {
	spec := PackageSpec{Group: p.Group, User: p.User}
	for _, f := range p.Files {
		spec.Files = append(spec.Files, FileSpec{Source: f.Source, Path: f.Path, Mode: f.Mode, Config: f.Config})
	}
	if p.Scripts != nil {
		spec.Scripts = ScriptSpec{
			Preinst: p.Scripts.Preinst, Postinst: p.Scripts.Postinst,
			Prerm: p.Scripts.Prerm, Postrm: p.Scripts.Postrm,
			Pre: p.Scripts.Pre, Post: p.Scripts.Post,
			Preun: p.Scripts.Preun, Postun: p.Scripts.Postun,
			Install: p.Scripts.Install, Remove: p.Scripts.Remove,
		}
	}
	return spec
}

var accountNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,31}$`)

func validateAccountName(field, name string) error {
	if name == "" {
		return nil
	}
	if !accountNameRE.MatchString(name) {
		return fmt.Errorf("package.%s: invalid name %q (use letters, digits, '_' or '-', starting with a letter or '_', max 32 chars)", field, name)
	}
	return nil
}

// normalizePackagePath makes a package path relative to the filesystem root,
// rejecting empty paths and traversal.
func normalizePackagePath(p string) (string, error) {
	p = filepath.ToSlash(strings.TrimSpace(p))
	p = strings.TrimPrefix(p, "/")
	clean := path.Clean(p)
	if clean == "." || clean == "" {
		return "", fmt.Errorf("package path is empty")
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("package path %q escapes the package root", p)
	}
	return clean, nil
}

func parseMode(mode string) (int64, error) {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return 0o644, nil
	}
	mode = strings.TrimPrefix(mode, "0o")
	mode = strings.TrimPrefix(mode, "0O")
	n, err := strconv.ParseUint(mode, 8, 32)
	if err != nil || n == 0 || n > 0o7777 {
		return 0, fmt.Errorf("invalid file mode %q (use octal, e.g. 0644 or 0755)", mode)
	}
	return int64(n), nil
}

func resolveProjectPath(projectDir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(projectDir, p)
}

// ResolvePackage discovers conventional extras and merges configured payload
// files and maintainer scripts for one binary name.
func ResolvePackage(projectDir, name string, spec PackageSpec) (ResolvedPackage, error) {
	var out ResolvedPackage
	if err := validateAccountName("group", spec.Group); err != nil {
		return out, err
	}
	if err := validateAccountName("user", spec.User); err != nil {
		return out, err
	}
	out.Group, out.User = spec.Group, spec.User

	extras, err := DiscoverExtras(projectDir, name)
	if err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for _, ex := range extras {
		seen[strings.TrimPrefix(filepath.ToSlash(ex.Path), "/")] = true
	}
	binaryPath := "usr/bin/" + name

	for _, fs := range spec.Files {
		source := strings.TrimSpace(fs.Source)
		if source == "" {
			return out, fmt.Errorf("package file entry needs a source")
		}
		src := resolveProjectPath(projectDir, source)
		info, err := os.Stat(src)
		if err != nil {
			return out, fmt.Errorf("package file %q: %w", fs.Source, err)
		}
		mode, err := parseMode(fs.Mode)
		if err != nil {
			return out, fmt.Errorf("package file %q: %w", fs.Source, err)
		}
		add := func(dest string, data []byte) error {
			dest, err := normalizePackagePath(dest)
			if err != nil {
				return err
			}
			if dest == binaryPath {
				return fmt.Errorf("package payload path %q conflicts with binary %s", dest, name)
			}
			if seen[dest] {
				return fmt.Errorf("duplicate package payload path %q", dest)
			}
			seen[dest] = true
			extras = append(extras, InstallFile{Path: dest, Data: data, Mode: mode, Config: fs.Config})
			return nil
		}
		if !info.IsDir() {
			dest := strings.TrimSpace(fs.Path)
			if dest == "" {
				dest = strings.TrimPrefix(filepath.ToSlash(source), "./")
			} else if raw := strings.TrimSpace(fs.Path); strings.HasSuffix(raw, "/") {
				dest = path.Join(dest, filepath.Base(src))
			}
			b, err := os.ReadFile(src)
			if err != nil {
				return out, fmt.Errorf("package file %q: %w", fs.Source, err)
			}
			if err := add(dest, b); err != nil {
				return out, err
			}
			continue
		}

		base := strings.TrimSpace(fs.Path)
		if base == "" {
			base = strings.TrimPrefix(filepath.ToSlash(source), "./")
		}
		// WalkDir is lexical, so package payload order stays deterministic.
		err = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(src, p)
			if err != nil {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			return add(path.Join(base, filepath.ToSlash(rel)), b)
		})
		if err != nil {
			return out, fmt.Errorf("package file %q: %w", fs.Source, err)
		}
	}

	scriptFields := []struct {
		name string
		src  string
		dst  *[]byte
	}{
		{"preinst", spec.Scripts.Preinst, &out.Scripts.Preinst},
		{"postinst", spec.Scripts.Postinst, &out.Scripts.Postinst},
		{"prerm", spec.Scripts.Prerm, &out.Scripts.Prerm},
		{"postrm", spec.Scripts.Postrm, &out.Scripts.Postrm},
		{"pre", spec.Scripts.Pre, &out.Scripts.Pre},
		{"post", spec.Scripts.Post, &out.Scripts.Post},
		{"preun", spec.Scripts.Preun, &out.Scripts.Preun},
		{"postun", spec.Scripts.Postun, &out.Scripts.Postun},
		{"install", spec.Scripts.Install, &out.Scripts.Install},
		{"remove", spec.Scripts.Remove, &out.Scripts.Remove},
	}
	for _, sf := range scriptFields {
		if strings.TrimSpace(sf.src) == "" {
			continue
		}
		b, err := os.ReadFile(resolveProjectPath(projectDir, strings.TrimSpace(sf.src)))
		if err != nil {
			return out, fmt.Errorf("package.scripts.%s: %w", sf.name, err)
		}
		*sf.dst = b
	}

	out.Extras = extras
	return out, nil
}

// validateInput rejects duplicate/unsafe payload paths and invalid account
// names for callers that construct Input directly.
func validateInput(in Input) error {
	if err := validateAccountName("group", in.Group); err != nil {
		return err
	}
	if err := validateAccountName("user", in.User); err != nil {
		return err
	}
	seen := map[string]bool{}
	binaryPath := "usr/bin/" + in.Name
	for _, ex := range in.Extras {
		p, err := normalizePackagePath(ex.Path)
		if err != nil {
			return err
		}
		if p == binaryPath {
			return fmt.Errorf("package payload path %q conflicts with binary %s", p, in.Name)
		}
		if seen[p] {
			return fmt.Errorf("duplicate package payload path %q", p)
		}
		seen[p] = true
	}
	return nil
}

func accountSnippet(user, group string) string {
	var b strings.Builder
	if group != "" {
		fmt.Fprintf(&b, "if ! getent group %s >/dev/null 2>&1; then\n  groupadd --system %s\nfi\n", group, group)
	}
	if user != "" {
		if group != "" {
			fmt.Fprintf(&b, "if ! getent passwd %s >/dev/null 2>&1; then\n  useradd --system --gid %s --no-create-home --shell /usr/sbin/nologin %s\nfi\n", user, group, user)
		} else {
			fmt.Fprintf(&b, "if ! getent passwd %s >/dev/null 2>&1; then\n  useradd --system --user-group --no-create-home --shell /usr/sbin/nologin %s\nfi\n", user, user)
		}
	}
	return b.String()
}

// scriptWithAccount merges the generated account setup into a maintainer
// script. When shebang is true and no custom script exists, a /bin/sh line is
// added. Custom script content is preserved; account setup runs first.
func scriptWithAccount(user, group string, custom []byte, shebang bool) []byte {
	snippet := accountSnippet(user, group)
	if snippet == "" {
		return custom
	}
	text := string(custom)
	if text == "" {
		body := snippet
		if shebang {
			body = "#!/bin/sh\n" + body
		}
		return []byte(body)
	}
	if strings.HasPrefix(text, "#!") {
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			return []byte(text[:i+1] + snippet + text[i+1:])
		}
		return []byte(text + "\n" + snippet)
	}
	body := snippet + text
	if shebang {
		body = "#!/bin/sh\n" + body
	}
	return []byte(body)
}

// configPaths returns sorted package-relative paths marked as config files.
func configPaths(extras []InstallFile) []string {
	var out []string
	for _, ex := range extras {
		if !ex.Config {
			continue
		}
		out = append(out, strings.TrimPrefix(filepath.ToSlash(ex.Path), "/"))
	}
	sort.Strings(out)
	return out
}
