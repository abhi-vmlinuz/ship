package pipeline

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestBumpStepSkipsWhenAlreadyAtVersion(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "v.go")
	content := "const Version = \"0.1.4\"\n"
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	rc := &Context{
		Project: config.Project{Path: dir, Version: config.ProjectVersion{
			Files: []config.VersionFile{{Path: "v.go", Pattern: `const Version = "{{version}}"`}},
		}},
		Version: "0.1.4", Tag: "v0.1.4",
	}
	err := BumpStep().Run(context.Background(), rc)
	var skip *SkipError
	if !errors.As(err, &skip) || !strings.Contains(skip.Reason, "already at 0.1.4") {
		t.Fatalf("err = %v, want SkipError already at 0.1.4", err)
	}
	got, _ := os.ReadFile(file)
	if string(got) != content {
		t.Fatalf("version file changed: %q", got)
	}
}

func TestRunnerJournalsAndLogsSkippedStep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v0.1.4.json")
	j, _ := LoadJournal(path)
	var log strings.Builder
	calls := 0
	steps := []Step{{Name: "bump", Run: func(context.Context, *Context) error {
		calls++
		return Skip("already at 0.1.4")
	}}}
	rc := &Context{Tag: "v0.1.4", Version: "0.1.4", Journal: j, Log: &log}
	if err := (&Runner{Steps: steps, Journal: j}).Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	saved, _ := LoadJournal(path)
	if saved.Steps["bump"].Status != StatusSkipped || saved.Steps["bump"].Detail != "already at 0.1.4" {
		t.Fatalf("journal step = %+v", saved.Steps["bump"])
	}
	if !strings.Contains(log.String(), "[1/1] bump skipped (already at 0.1.4)") {
		t.Fatalf("log = %q", log.String())
	}
	log.Reset()
	j2, _ := LoadJournal(path)
	if err := (&Runner{Steps: steps, Journal: j2, Resume: true}).Run(context.Background(), &Context{Tag: "v0.1.4", Version: "0.1.4", Journal: j2, Log: &log}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("resume re-ran skipped step: calls = %d", calls)
	}
}
