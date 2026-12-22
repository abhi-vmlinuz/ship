package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitHubProviderUsesGh(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$GH_LOG\"\n"
	os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("GH_LOG", log)

	p, err := New("github")
	if err != nil {
		t.Fatal(err)
	}
	err = p.CreateRelease(context.Background(), Release{Owner: "me", Repo: "x", Tag: "v1.0.0", Title: "v1.0.0", Notes: "notes"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "release create v1.0.0") || !strings.Contains(string(b), "--repo me/x") {
		t.Fatalf("log = %q", b)
	}
	if err := p.CreateRelease(context.Background(), Release{Owner: "me", Repo: "x", Tag: "v1.0.1-beta", Title: "v1.0.1-beta", Notes: "notes", Prerelease: true}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(log)
	if !strings.Contains(string(b), "--prerelease") {
		t.Fatalf("prerelease flag missing: %q", b)
	}
}

func TestGitHubProviderEditReleasePassesNotesOnStdin(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "log")
	stdin := filepath.Join(t.TempDir(), "stdin")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$GH_LOG\"\ncat > \"$GH_STDIN\"\n"
	os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("GH_LOG", log)
	t.Setenv("GH_STDIN", stdin)

	p, err := New("github")
	if err != nil {
		t.Fatal(err)
	}
	notes := "## What changed\n\n- new package\n"
	if err := p.EditRelease(context.Background(), "me", "x", "v1.0.0", notes); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "release edit v1.0.0") || !strings.Contains(string(b), "--repo me/x") || !strings.Contains(string(b), "--notes-file -") {
		t.Fatalf("log = %q", b)
	}
	got, _ := os.ReadFile(stdin)
	if string(got) != notes {
		t.Fatalf("stdin = %q, want %q", got, notes)
	}
}
