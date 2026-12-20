package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func init() { Register(nodeAdapter{}) }

type nodeAdapter struct{}

type packageJSON struct {
	Name    string            `json:"name"`
	Version string            `json:"version"`
	Scripts map[string]string `json:"scripts"`
	Bin     json.RawMessage   `json:"bin"`
}

func (nodeAdapter) Name() string { return "node" }

// DefaultTargets is a placeholder: JS bundles are platform-independent.
func (nodeAdapter) DefaultTargets() []Target {
	return []Target{{OS: "linux", Arch: "amd64"}}
}

func (nodeAdapter) Detect(dir string) (*Detection, bool) {
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		return nil, false
	}
	d := &Detection{Adapter: "node", Language: "javascript"}
	d.VersionSources = append(d.VersionSources, VersionSource{
		Kind: VersionRegex, Path: "package.json", Pattern: `"version": "{{version}}"`,
	})
	d.Warnings = append(d.Warnings, "node artifacts are platform-independent; targets only label the asset")
	return d, true
}

func (nodeAdapter) Build(ctx context.Context, req BuildRequest) ([]Artifact, error) {
	b, err := os.ReadFile(filepath.Join(req.Project.Path, "package.json"))
	if err != nil {
		return nil, err
	}
	var pkg packageJSON
	if err := json.Unmarshal(b, &pkg); err != nil {
		return nil, err
	}
	if _, ok := pkg.Scripts["build"]; ok {
		cmd := exec.CommandContext(ctx, "npm", "run", "build")
		cmd.Dir = req.Project.Path
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("npm run build: %v: %s", err, out)
		}
	}
	dist := filepath.Join(req.Project.Path, "dist")
	var arts []Artifact
	err = filepath.Walk(dist, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		name := filepath.Base(path)
		dst := filepath.Join(req.OutDir, name)
		if err := copyFile(path, dst, 0o755); err != nil {
			return err
		}
		arts = append(arts, Artifact{Path: dst, Name: name})
		return nil
	})
	if err != nil || len(arts) == 0 {
		return nil, fmt.Errorf("node adapter: no dist/ output to package")
	}
	return arts, nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = out.ReadFrom(in)
	return err
}
