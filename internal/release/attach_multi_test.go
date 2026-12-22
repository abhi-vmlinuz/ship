package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func debDataNames(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const magic = "!<arch>\n"
	if !strings.HasPrefix(string(b), magic) {
		t.Fatal("not an ar archive")
	}
	rest := b[len(magic):]
	for len(rest) >= 60 {
		name := strings.TrimSpace(string(rest[:16]))
		var s int
		if _, err := fmt.Sscanf(strings.TrimSpace(string(rest[48:58])), "%d", &s); err != nil {
			t.Fatalf("bad ar size %q", rest[48:58])
		}
		data := rest[60 : 60+s]
		if name == "data.tar.gz" {
			gz, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			tr := tar.NewReader(gz)
			var names []string
			for {
				hdr, err := tr.Next()
				if err != nil {
					return names
				}
				names = append(names, hdr.Name)
			}
		}
		rest = rest[60+s:]
		if s%2 == 1 && len(rest) > 0 {
			rest = rest[1:]
		}
	}
	t.Fatal("data.tar.gz not found")
	return nil
}

func TestAttachSupportsMultiComponentFlatRelease(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dist := t.TempDir()
	t.Setenv("SHIP_LOCAL_DIR", dist)

	binDir := t.TempDir()
	script := "#!/bin/sh\nsig=\"\"\nprev=\"\"\nfor a in \"$@\"; do\n  if [ \"$prev\" = \"-x\" ]; then sig=\"$a\"; fi\n  prev=\"$a\"\ndone\necho fake > \"$sig\"\n"
	if err := os.WriteFile(filepath.Join(binDir, "minisign"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))
	key := filepath.Join(t.TempDir(), "minisign.key")
	if err := os.WriteFile(key, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveGlobal(config.Global{Sign: config.SignConfig{Key: key}}); err != nil {
		t.Fatal(err)
	}

	repo := t.TempDir()
	if err := config.SaveProject(repo, config.Project{
		Name: "nexus", Forge: "local", Owner: "o", Repo: "r",
		Build: config.ProjectBuild{Adapter: "multi", Asset: "flat", Targets: []string{"linux/amd64"}},
		Components: []config.Component{
			{Name: "nexus-cli", Path: ".", Adapter: "go", Bins: []string{"nexus-cli=example.com/nexus/cli"}},
			{Name: "nexus-node-agent", Path: ".", Adapter: "rust"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "man"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "completions"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(repo, "man", "nexus-cli.1"), []byte("man"), 0o644)
	os.WriteFile(filepath.Join(repo, "completions", "nexus-cli.bash"), []byte("bash"), 0o644)

	relDir := filepath.Join(dist, "v0.1.0")
	if err := os.MkdirAll(relDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"nexus-cli-linux-amd64", "nexus-node-agent-linux-amd64"} {
		if err := os.WriteFile(filepath.Join(relDir, name), []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var log bytes.Buffer
	if _, err := Attach(context.Background(), AttachOptions{Dir: repo, Tag: "v0.1.0", Formats: []string{"deb"}, Log: &log}); err != nil {
		t.Fatalf("attach: %v\nlog:\n%s", err, log.String())
	}
	for _, want := range []string{"nexus-cli_0.1.0_amd64.deb", "nexus-node-agent_0.1.0_amd64.deb"} {
		if _, err := os.Stat(filepath.Join(relDir, want)); err != nil {
			t.Fatalf("missing %s: %v\nlog:\n%s", want, err, log.String())
		}
	}
	names := strings.Join(debDataNames(t, filepath.Join(relDir, "nexus-cli_0.1.0_amd64.deb")), ",")
	if !strings.Contains(names, "usr/bin/nexus-cli") || !strings.Contains(names, "usr/share/man/man1/nexus-cli.1") || !strings.Contains(names, "usr/share/bash-completion/completions/nexus-cli") {
		t.Fatalf("nexus-cli deb payload = %s", names)
	}
}
