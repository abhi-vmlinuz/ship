package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitLabProviderUsesGlab(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "log")
	stdin := filepath.Join(t.TempDir(), "stdin")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$GLAB_LOG"
if [ "$1" = "release" ] && [ "$2" = "view" ]; then
  printf '{"assets":{"links":[{"name":"a.tar.gz"},{"name":"checksums.txt"}]}}'
fi
cat >> "$GLAB_STDIN"
`
	if err := os.WriteFile(filepath.Join(bin, "glab"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("GLAB_LOG", log)
	t.Setenv("GLAB_STDIN", stdin)

	p, err := New("gitlab")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := p.AuthStatus(ctx); err != nil {
		t.Fatal(err)
	}
	exists, err := p.ReleaseExists(ctx, "me", "x", "v1.0.0")
	if err != nil || !exists {
		t.Fatalf("ReleaseExists = %v, %v", exists, err)
	}
	if err := p.CreateRelease(ctx, Release{Owner: "me", Repo: "x", Tag: "v1.0.0", Title: "v1.0.0", Notes: "first notes\n"}); err != nil {
		t.Fatal(err)
	}
	if err := p.EditRelease(ctx, "me", "x", "v1.0.0", "edited notes\n"); err != nil {
		t.Fatal(err)
	}
	if err := p.UploadAsset(ctx, "me", "x", "v1.0.0", "/tmp/a.tar.gz"); err != nil {
		t.Fatal(err)
	}
	names, err := p.ListAssets(ctx, "me", "x", "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "a.tar.gz,checksums.txt" {
		t.Fatalf("assets = %v", names)
	}
	if err := p.DownloadAsset(ctx, "me", "x", "v1.0.0", "a.tar.gz", "/tmp/d"); err != nil {
		t.Fatal(err)
	}

	b, _ := os.ReadFile(log)
	text := string(b)
	for _, want := range []string{
		"auth status",
		"release view v1.0.0 --repo me/x",
		"release create v1.0.0 --repo me/x --name v1.0.0 --notes-file -",
		"release upload v1.0.0 /tmp/a.tar.gz --repo me/x",
		"release view v1.0.0 --repo me/x --output json",
		"release download v1.0.0 --repo me/x --asset-name a.tar.gz --dir /tmp/d",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("glab log missing %q:\n%s", want, text)
		}
	}
	in, _ := os.ReadFile(stdin)
	if !strings.Contains(string(in), "first notes") || !strings.Contains(string(in), "edited notes") {
		t.Fatalf("stdin did not receive release notes: %q", in)
	}
}

func TestGitLabProviderMissingRelease(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "glab"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	p, _ := New("gitlab")
	exists, err := p.ReleaseExists(context.Background(), "me", "x", "v9.9.9")
	if err != nil || exists {
		t.Fatalf("ReleaseExists = %v, %v; want false, nil", exists, err)
	}
}
