package adapter

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func init() { Register(pythonAdapter{}) }

type pythonAdapter struct{}

func (pythonAdapter) Name() string { return "python" }

// DefaultTargets is a placeholder: wheels are platform-independent.
func (pythonAdapter) DefaultTargets() []Target {
	return []Target{{OS: "linux", Arch: "amd64"}}
}

func (pythonAdapter) Detect(dir string) (*Detection, bool) {
	if _, err := os.Stat(filepath.Join(dir, "pyproject.toml")); err != nil {
		return nil, false
	}
	d := &Detection{Adapter: "python", Language: "python"}
	d.VersionSources = append(d.VersionSources, VersionSource{
		Kind: VersionRegex, Path: "pyproject.toml", Section: "project", Pattern: `version = "{{version}}"`,
	})
	d.Warnings = append(d.Warnings, "python artifacts are platform-independent; targets only label the asset")
	return d, true
}

func (pythonAdapter) Build(ctx context.Context, req BuildRequest) ([]Artifact, error) {
	cmd := exec.CommandContext(ctx, "uv", "build", "--out-dir", req.OutDir)
	cmd.Dir = req.Project.Path
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("uv build: %v: %s", err, out)
	}
	entries, err := os.ReadDir(req.OutDir)
	if err != nil {
		return nil, err
	}
	var arts []Artifact
	for _, e := range entries {
		if !e.IsDir() {
			arts = append(arts, Artifact{Path: filepath.Join(req.OutDir, e.Name()), Name: e.Name()})
		}
	}
	if len(arts) == 0 {
		return nil, fmt.Errorf("python adapter: uv build produced nothing")
	}
	return arts, nil
}
