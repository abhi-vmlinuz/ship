package pipeline

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestRunnerLogsProgress(t *testing.T) {
	var log strings.Builder
	j, _ := LoadJournal(filepath.Join(t.TempDir(), "v1.json"))
	steps := []Step{{Name: "alpha", Run: func(context.Context, *Context) error { return nil }}}
	if err := (&Runner{Steps: steps, Journal: j}).Run(context.Background(), &Context{Tag: "v1", Journal: j, Log: &log}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "[1/1] alpha") || !strings.Contains(log.String(), "ok") {
		t.Fatalf("log = %q", log.String())
	}
}

func TestRunnerLogsFailure(t *testing.T) {
	var log strings.Builder
	j, _ := LoadJournal(filepath.Join(t.TempDir(), "v1.json"))
	steps := []Step{{Name: "bad", Run: func(context.Context, *Context) error { return errors.New("boom") }}}
	if err := (&Runner{Steps: steps, Journal: j}).Run(context.Background(), &Context{Tag: "v1", Journal: j, Log: &log}); err == nil {
		t.Fatal("want error")
	}
	if !strings.Contains(log.String(), "failed") {
		t.Fatalf("log = %q", log.String())
	}
}

func TestBuildStepLogsArtifacts(t *testing.T) {
	var log strings.Builder
	rc := &Context{
		Project: config.Project{Name: "x", Path: t.TempDir(), Build: config.ProjectBuild{
			Adapter: "generic", Command: `echo '#!/bin/sh' > "$OUT_DIR/x" && chmod +x "$OUT_DIR/x"`,
		}},
		Targets: []adapter.Target{{OS: "linux", Arch: "amd64"}},
		WorkDir: t.TempDir(), Version: "1.0.0", Log: &log,
	}
	if err := BuildStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "built x for linux/amd64") {
		t.Fatalf("log = %q", log.String())
	}
}
