package pipeline

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/provider"
)

func TestRunnerAcceptsNilContext(t *testing.T) {
	j, _ := LoadJournal(filepath.Join(t.TempDir(), "v1.json"))
	var got context.Context = context.Background()
	steps := []Step{{Name: "s", Run: func(ctx context.Context, _ *Context) error { got = ctx; return nil }}}
	if err := (&Runner{Steps: steps, Journal: j}).Run(nil, &Context{Tag: "v1", Journal: j}); err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("step received nil context")
	}
}

func TestRunnerDryRunDoesNotPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.json")
	j, _ := LoadJournal(path)
	steps := []Step{{Name: "s", Run: func(context.Context, *Context) error { return nil }}}
	rc := &Context{Tag: "v1", Journal: j, DryRun: true}
	if err := (&Runner{Steps: steps, Journal: j}).Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("journal written during dry-run: %v", err)
	}
}

func TestJournalPersistsAssets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.json")
	j, _ := LoadJournal(path)
	j.Assets = []string{"/x/a.tar.gz"}
	if err := j.Save(path); err != nil {
		t.Fatal(err)
	}
	got, _ := LoadJournal(path)
	if len(got.Assets) != 1 || got.Assets[0] != "/x/a.tar.gz" {
		t.Fatalf("assets = %v", got.Assets)
	}
}

func TestPackageStepDryRunNeedsNoArtifacts(t *testing.T) {
	var log strings.Builder
	rc := &Context{Project: config.Project{Name: "x"}, Version: "1.0.0", Targets: []adapter.Target{{OS: "linux", Arch: "amd64"}}, DryRun: true, Log: &log}
	if err := PackageStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "x_1.0.0_linux_amd64") {
		t.Fatalf("log = %q", log.String())
	}
}

func TestSignStepRefusesEmptyAssets(t *testing.T) {
	rc := &Context{WorkDir: t.TempDir(), Journal: &Journal{Steps: map[string]StepState{}}}
	if err := SignStep().Run(context.Background(), rc); err == nil {
		t.Fatal("want error")
	}
}

func TestBuildStepCommandOverridesAdapter(t *testing.T) {
	rc := &Context{
		Project: config.Project{Name: "x", Path: t.TempDir(), Build: config.ProjectBuild{
			Adapter: "go", Bins: []string{"x=."},
			Command: `echo '#!/bin/sh' > "$OUT_DIR/custom" && chmod +x "$OUT_DIR/custom"`,
		}},
		Targets: []adapter.Target{{OS: "linux", Arch: "amd64"}}, WorkDir: t.TempDir(), Version: "1.0.0",
	}
	if err := BuildStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	arts := rc.Artifacts["linux/amd64"]
	if len(arts) != 1 || arts[0].Name != "custom" {
		t.Fatalf("arts = %+v", arts)
	}
}

func TestPublishStepCreatesReleaseAndIsIdempotent(t *testing.T) {
	t.Setenv("SHIP_LOCAL_DIR", t.TempDir())
	prov, err := provider.New("local")
	if err != nil {
		t.Fatal(err)
	}
	asset := filepath.Join(t.TempDir(), "x_1.0.0_linux_amd64.tar.gz")
	os.WriteFile(asset, []byte("x"), 0o644)
	rc := &Context{Project: config.Project{Owner: "o", Repo: "r"}, Tag: "v1.0.0", Provider: prov, Assets: []string{asset}}
	for i := 0; i < 2; i++ {
		if err := PublishStep().Run(context.Background(), rc); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("SHIP_LOCAL_DIR"), "v1.0.0", filepath.Base(asset))); err != nil {
		t.Fatal(err)
	}
}
