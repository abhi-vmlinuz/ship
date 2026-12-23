package release

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/provider"
)

type attachFakeProvider struct {
	exists  bool
	assets  []string
	edits   []string
	uploads []string
}

func (f *attachFakeProvider) Name() string                     { return "fakeattach" }
func (f *attachFakeProvider) AuthStatus(context.Context) error { return nil }
func (f *attachFakeProvider) ReleaseExists(context.Context, string, string, string) (bool, error) {
	return f.exists, nil
}
func (f *attachFakeProvider) CreateRelease(context.Context, provider.Release) error { return nil }
func (f *attachFakeProvider) EditRelease(_ context.Context, _, _, _, notes string) error {
	f.edits = append(f.edits, notes)
	return nil
}
func (f *attachFakeProvider) UploadAsset(_ context.Context, _, _, _, path string) error {
	f.uploads = append(f.uploads, filepath.Base(path))
	return nil
}
func (f *attachFakeProvider) ListAssets(context.Context, string, string, string) ([]string, error) {
	return f.assets, nil
}
func (f *attachFakeProvider) DownloadAsset(context.Context, string, string, string, string, string) error {
	return nil
}

func TestAttachNotesOnlyAndOptionalNotes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	fake := &attachFakeProvider{exists: true}
	provider.Register("fakeattach", func() provider.Provider { return fake })
	repo := t.TempDir()
	if err := config.SaveProject(repo, config.Project{Name: "demo", Forge: "fakeattach", Owner: "o", Repo: "r"}); err != nil {
		t.Fatal(err)
	}
	notesFile := filepath.Join(t.TempDir(), "notes.md")
	notes := "## Updated description\n"
	if err := os.WriteFile(notesFile, []byte(notes), 0o644); err != nil {
		t.Fatal(err)
	}

	var log bytes.Buffer
	if _, err := Attach(context.Background(), AttachOptions{Dir: repo, Tag: "v0.1.0", NotesFile: notesFile, DryRun: true, Log: &log}); err != nil {
		t.Fatal(err)
	}
	if len(fake.edits) != 0 {
		t.Fatal("dry run edited release notes")
	}
	if !strings.Contains(log.String(), "would edit release notes") {
		t.Fatalf("dry-run log = %q", log.String())
	}

	if _, err := Attach(context.Background(), AttachOptions{Dir: repo, Tag: "v0.1.0", NotesFile: notesFile, Log: &log}); err != nil {
		t.Fatal(err)
	}
	if len(fake.edits) != 1 || fake.edits[0] != notes {
		t.Fatalf("edits = %+v", fake.edits)
	}
	if len(fake.uploads) != 0 {
		t.Fatalf("notes-only attach uploaded assets: %+v", fake.uploads)
	}

	if _, err := Attach(context.Background(), AttachOptions{Dir: repo, Tag: "v0.1.0"}); err == nil || !strings.Contains(err.Error(), "no package formats requested") {
		t.Fatalf("no formats/no notes error = %v", err)
	}
	if _, err := Attach(context.Background(), AttachOptions{Dir: repo, Tag: "v0.1.0", NotesFile: filepath.Join(t.TempDir(), "missing.md")}); err == nil || !strings.Contains(err.Error(), "notes file") {
		t.Fatalf("missing notes file error = %v", err)
	}
}

func TestAttachEmptyReleaseErrorsEvenInDryRun(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	fake := &attachFakeProvider{exists: true, assets: nil}
	provider.Register("fakeattachempty", func() provider.Provider { return fake })
	repo := t.TempDir()
	if err := config.SaveProject(repo, config.Project{Name: "ports", Forge: "fakeattachempty", Owner: "o", Repo: "r"}); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	_, err := Attach(context.Background(), AttachOptions{Dir: repo, Tag: "v0.1.2", Formats: []string{"deb"}, DryRun: true, Log: &log})
	if err == nil || !strings.Contains(err.Error(), "no released binaries found for ports v0.1.2") {
		t.Fatalf("error = %v, want clear empty-release error", err)
	}
	if strings.Contains(log.String(), "edited release") {
		t.Fatalf("log claimed an edit on empty release: %q", log.String())
	}
}
