package adapter

import (
	"context"
	"path/filepath"
)

func init() { Register(shellAdapter{}) }

type shellAdapter struct{}

func (shellAdapter) Name() string { return "shell" }

func (shellAdapter) DefaultTargets() []Target {
	return []Target{{OS: "linux", Arch: "amd64"}}
}

func (shellAdapter) Detect(dir string) (*Detection, bool) {
	scripts, _ := filepath.Glob(filepath.Join(dir, "*.sh"))
	if len(scripts) == 0 {
		return nil, false
	}
	d := &Detection{Adapter: "shell", Language: "shell"}
	for _, s := range scripts {
		d.Payload = append(d.Payload, filepath.Base(s))
	}
	return d, true
}

func (shellAdapter) Build(ctx context.Context, req BuildRequest) ([]Artifact, error) {
	scripts, _ := filepath.Glob(filepath.Join(req.Project.Path, "*.sh"))
	var arts []Artifact
	for _, s := range scripts {
		name := filepath.Base(s)
		dst := filepath.Join(req.OutDir, name)
		if err := copyFile(s, dst, 0o755); err != nil {
			return nil, err
		}
		arts = append(arts, Artifact{Path: dst, Name: name})
	}
	return arts, nil
}
