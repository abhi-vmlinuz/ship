package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestPromptFormats(t *testing.T) {
	cases := []struct{ in, want string }{
		{"deb,rpm\n", "deb,rpm"},
		{"\n", ""},
		{"deb, msi, xbps\n", "deb,xbps"},
		{"", ""},
	}
	for _, c := range cases {
		got := strings.Join(promptFormats(strings.NewReader(c.in), io.Discard), ",")
		if got != c.want {
			t.Fatalf("%q -> %q, want %q", c.in, got, c.want)
		}
	}
}

func TestInitFormatsFlag(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n"), 0o644)
	old, _ := os.Getwd()
	defer os.Chdir(old)
	os.Chdir(dir)
	var out, errb bytes.Buffer
	if code := Run([]string{"init", "--formats", "deb,xbps"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d: %s", code, errb.String())
	}
	p, err := config.LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(p.Package.Formats, ","); got != "tar.gz,deb,xbps" {
		t.Fatalf("formats = %q", got)
	}
}
