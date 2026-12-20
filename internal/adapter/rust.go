package adapter

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func init() { Register(rustAdapter{}) }

type rustAdapter struct{}

func (rustAdapter) Name() string { return "rust" }

var cargoVersionRE = regexp.MustCompile(`(?m)^version\s*=\s*"([^"]+)"`)
var cargoNameRE = regexp.MustCompile(`(?m)^name\s*=\s*"([^"]+)"`)

func (rustAdapter) Detect(dir string) (*Detection, bool) {
	if _, err := os.Stat(filepath.Join(dir, "Cargo.toml")); err != nil {
		return nil, false
	}
	d := &Detection{Adapter: "rust", Language: "rust"}
	d.VersionSources = append(d.VersionSources, VersionSource{
		Kind: VersionRegex, Path: "Cargo.toml", Section: "package", Pattern: `version = "{{version}}"`,
	})
	for _, p := range []string{"README.md", "LICENSE", "completions"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err == nil {
			d.Payload = append(d.Payload, p)
		}
	}
	return d, true
}

func (rustAdapter) DefaultTargets() []Target {
	h := hostTarget()
	if h == (Target{}) {
		return nil
	}
	return []Target{h}
}

// hostTarget reports the machine's own target from rustc.
func hostTarget() Target {
	out, err := exec.Command("rustc", "-vV").Output()
	if err != nil {
		return Target{}
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "host: ") {
			t, _ := targetFromTriple(strings.TrimSpace(strings.TrimPrefix(line, "host: ")))
			return t
		}
	}
	return Target{}
}

func targetFromTriple(triple string) (Target, error) {
	switch triple {
	case "x86_64-unknown-linux-gnu":
		return Target{OS: "linux", Arch: "amd64"}, nil
	case "aarch64-unknown-linux-gnu":
		return Target{OS: "linux", Arch: "arm64"}, nil
	}
	return Target{}, fmt.Errorf("unsupported rust host triple %q", triple)
}

// rustTriple maps a canonical target to a Rust target triple, "" when unsupported.
func rustTriple(t Target) string {
	switch t {
	case Target{OS: "linux", Arch: "amd64"}:
		return "x86_64-unknown-linux-gnu"
	case Target{OS: "linux", Arch: "arm64"}:
		return "aarch64-unknown-linux-gnu"
	}
	return ""
}

func (rustAdapter) ValidateTarget(t Target) error {
	triple := rustTriple(t)
	if triple == "" {
		return fmt.Errorf("rust adapter cannot build %s", t)
	}
	if hostTarget() == t {
		return nil
	}
	out, err := exec.Command("rustup", "target", "list", "--installed").Output()
	if err != nil {
		return fmt.Errorf("rust target %s not verified: %v", triple, err)
	}
	for _, l := range strings.Fields(string(out)) {
		if l == triple {
			return nil
		}
	}
	return fmt.Errorf("rust target %s not installed (rustup target add %s)", triple, triple)
}

func (rustAdapter) Build(ctx context.Context, req BuildRequest) ([]Artifact, error) {
	triple := rustTriple(req.Target)
	if triple == "" {
		return nil, fmt.Errorf("rust adapter: unsupported target %s", req.Target)
	}
	b, err := os.ReadFile(filepath.Join(req.Project.Path, "Cargo.toml"))
	if err != nil {
		return nil, err
	}
	m := cargoNameRE.FindStringSubmatch(string(b))
	if m == nil {
		return nil, fmt.Errorf("rust adapter: no package name in Cargo.toml")
	}
	name := m[1]

	cmd := exec.CommandContext(ctx, "cargo", "build", "--release", "--target", triple)
	cmd.Dir = req.Project.Path
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("cargo build: %v: %s", err, out)
	}
	src := filepath.Join(req.Project.Path, "target", triple, "release", name)
	dst := filepath.Join(req.OutDir, name)
	in, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return nil, err
	}
	defer out.Close()
	if _, err := out.ReadFrom(in); err != nil {
		return nil, err
	}
	return []Artifact{{Path: dst, Name: name}}, nil
}
