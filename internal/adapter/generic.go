package adapter

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func init() { RegisterFallback(genericAdapter{}) }

type genericAdapter struct{}

func (genericAdapter) Name() string { return "generic" }

func (genericAdapter) DefaultTargets() []Target {
	return []Target{{OS: "linux", Arch: "amd64"}}
}

// Detect always matches: it is only consulted when nothing else did.
func (genericAdapter) Detect(dir string) (*Detection, bool) {
	d := &Detection{Adapter: "generic", Language: "unknown"}
	d.Warnings = append(d.Warnings, "generic adapter: set [build].command")
	return d, true
}

func (genericAdapter) Build(ctx context.Context, req BuildRequest) ([]Artifact, error) {
	if req.Project.Build.Command == "" {
		return nil, fmt.Errorf("generic adapter: [build].command is empty")
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", req.Project.Build.Command)
	cmd.Dir = req.Project.Path
	cmd.Env = append(os.Environ(),
		"VERSION="+req.Version,
		"TARGET_OS="+req.Target.OS,
		"TARGET_ARCH="+req.Target.Arch,
		"OUT_DIR="+req.OutDir,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("generic build: %v: %s", err, out)
	}
	entries, err := os.ReadDir(req.OutDir)
	if err != nil {
		return nil, err
	}
	var arts []Artifact
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, _ := e.Info()
		if info.Mode()&0o111 == 0 {
			continue
		}
		arts = append(arts, Artifact{Path: filepath.Join(req.OutDir, e.Name()), Name: e.Name()})
	}
	if len(arts) == 0 {
		return nil, fmt.Errorf("generic adapter: command produced no executables in OUT_DIR")
	}
	return arts, nil
}
