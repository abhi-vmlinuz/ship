package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/provider"
)

func TestPublishStepRetagUpdatesNotesFromFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SHIP_LOCAL_DIR", dir)
	prov, err := provider.New("local")
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "v1.0.0"), 0o755)
	asset := filepath.Join(t.TempDir(), "x_1.0.0_linux_amd64.tar.gz")
	if err := os.WriteFile(asset, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	rc := &Context{
		Project: config.Project{Owner: "o", Repo: "r"}, Tag: "v1.0.0",
		Provider: prov, Assets: []string{asset},
		Retag: true, UpdateNotes: true, Notes: "## Updated notes\n",
	}
	if err := PublishStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, ".notes", "v1.0.0.md"))
	if err != nil || string(got) != "## Updated notes\n" {
		t.Fatalf("notes = %q, err = %v", got, err)
	}
}

func TestPublishStepOnlyUpdatesNotesForRetagWithNotes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SHIP_LOCAL_DIR", dir)
	prov, err := provider.New("local")
	if err != nil {
		t.Fatal(err)
	}
	asset := filepath.Join(t.TempDir(), "x_1.0.0_linux_amd64.tar.gz")
	if err := os.WriteFile(asset, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Existing release, retag without a notes file: no EditRelease.
	os.MkdirAll(filepath.Join(dir, "v1.0.0"), 0o755)
	rc := &Context{
		Project: config.Project{Owner: "o", Repo: "r"}, Tag: "v1.0.0",
		Provider: prov, Assets: []string{asset},
		Retag: true, UpdateNotes: false, Notes: "generated notes",
	}
	if err := PublishStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".notes", "v1.0.0.md")); !os.IsNotExist(err) {
		t.Fatalf("notes should not be edited without UpdateNotes: %v", err)
	}

	// Existing release, notes update requested but not retagging: no EditRelease.
	os.MkdirAll(filepath.Join(dir, "v1.0.1"), 0o755)
	rc.Tag = "v1.0.1"
	rc.Retag = false
	rc.UpdateNotes = true
	if err := PublishStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".notes", "v1.0.1.md")); !os.IsNotExist(err) {
		t.Fatalf("notes should only update on retag: %v", err)
	}

	// Dry run reports the planned notes update without writing.
	var log strings.Builder
	rc.Tag = "v1.0.2"
	rc.Retag = true
	rc.DryRun = true
	rc.Log = &log
	if err := PublishStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "would update release notes for v1.0.2") {
		t.Fatalf("dry-run log = %q", log.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".notes", "v1.0.2.md")); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote notes: %v", err)
	}
}
