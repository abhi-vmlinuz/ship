package adapter

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func init() { Register(goAdapter{}) }

type goAdapter struct{}

func (goAdapter) Name() string { return "go" }

func (goAdapter) DefaultTargets() []Target {
	return []Target{{OS: "linux", Arch: "amd64"}, {OS: "linux", Arch: "arm64"}}
}

var (
	goVersionRE   = regexp.MustCompile(`(?m)^[ \t]*(?:const|var)[ \t]+[Vv]ersion[ \t]*=[ \t]*"([^"]+)"`)
	makeLdflagsRE = regexp.MustCompile(`-X\s+[\w./]+(?:version|Version)=[^\s"']+`)
)

func (goAdapter) Detect(dir string) (*Detection, bool) {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return nil, false
	}
	d := &Detection{Adapter: "go", Language: "go"}

	cmd := exec.Command("go", "list", "-f", `{{if eq .Name "main"}}{{.ImportPath}}{{end}}`, "./...")
	cmd.Dir = dir
	if out, err := cmd.Output(); err == nil {
		for _, imp := range strings.Fields(string(out)) {
			name := filepath.Base(imp)
			if name == "cmd" || name == "main" {
				if parent := filepath.Base(filepath.Dir(imp)); parent != "." && parent != string(filepath.Separator) {
					name = parent
				}
			}
			d.Bins = append(d.Bins, name+"="+imp)
		}
	}
	if len(d.Bins) == 0 {
		d.Warnings = append(d.Warnings, "no main packages found; set [build].bins")
	}

	filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() {
			if e.Name() == "vendor" || e.Name() == ".git" || e.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		switch {
		case strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go"):
			b, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			for _, m := range goVersionRE.FindAllStringSubmatch(string(b), -1) {
				placeholder := "{{version}}"
				if strings.HasPrefix(m[1], "v") {
					placeholder = "{{tag}}"
				}
				d.VersionSources = append(d.VersionSources, VersionSource{
					Kind: VersionRegex, Path: rel,
					Pattern: strings.Replace(m[0], m[1], placeholder, 1),
				})
			}
		case filepath.Base(path) == "Makefile":
			b, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			for _, m := range makeLdflagsRE.FindAllString(string(b), -1) {
				d.Warnings = append(d.Warnings, "Makefile injects version via ldflags ("+m+"); set [version].ldflags")
			}
		}
		return nil
	})

	for _, p := range []string{"man", "completions"} {
		if fi, err := os.Stat(filepath.Join(dir, p)); err == nil && fi.IsDir() {
			d.Payload = append(d.Payload, p+"/")
		}
	}
	return d, true
}

func (goAdapter) ValidateTarget(t Target) error {
	if t.OS != "linux" || (t.Arch != "amd64" && t.Arch != "arm64") {
		return fmt.Errorf("go adapter cannot build %s (linux/amd64 or linux/arm64)", t)
	}
	return nil
}

func (goAdapter) Build(ctx context.Context, req BuildRequest) ([]Artifact, error) {
	if len(req.Project.Build.Bins) == 0 {
		return nil, fmt.Errorf("go adapter: no binaries configured (set [build].bins)")
	}
	var arts []Artifact
	for _, b := range req.Project.Build.Bins {
		name, pkg, ok := strings.Cut(b, "=")
		if !ok || name == "" || pkg == "" {
			return nil, fmt.Errorf("invalid bin %q, want name=package", b)
		}
		out := filepath.Join(req.OutDir, name)
		args := []string{"build", "-trimpath", "-o", out}
		if req.Project.Version.LDFlags != "" {
			args = append(args, "-ldflags", strings.ReplaceAll(req.Project.Version.LDFlags, "{{version}}", req.Version))
		}
		args = append(args, pkg)
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir = req.Project.Path
		cmd.Env = append(os.Environ(), "GOOS="+req.Target.OS, "GOARCH="+req.Target.Arch, "CGO_ENABLED=0")
		cmd.Env = append(cmd.Env, req.Project.Build.Env...)
		if outb, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("go build %s: %v: %s", name, err, outb)
		}
		arts = append(arts, Artifact{Path: out, Name: name})
	}
	return arts, nil
}
