package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func stubOnboardMinisign(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	script := `#!/bin/sh
pub=""
key=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-p" ]; then pub="$a"; fi
  if [ "$prev" = "-s" ]; then key="$a"; fi
  prev="$a"
done
printf 'stub-secret\n' > "$key"
printf 'untrusted comment: minisign public key STUB\nRWSfUDYXItakmrwrk70dj0/vFBkzwKtaMFDa37nh4tzMJBeRkQAMxKM8\n' > "$pub"
`
	if err := os.WriteFile(filepath.Join(bin, "minisign"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

func TestOnboardCLIIdempotentAndMirrored(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	stubOnboardMinisign(t)

	var out, errb bytes.Buffer
	if code := Run([]string{"onboard", "--json"}, &out, &errb); code != 0 {
		t.Fatalf("first onboard exit = %d stderr = %q", code, errb.String())
	}
	var first struct {
		Created bool `json:"created"`
		State   struct {
			Done    bool   `json:"done"`
			KeyPath string `json:"key_path"`
		} `json:"state"`
	}
	if err := json.Unmarshal(out.Bytes(), &first); err != nil {
		t.Fatalf("json = %q: %v", out.String(), err)
	}
	if !first.Created || !first.State.Done {
		t.Fatalf("first = %+v", first)
	}
	key, _ := os.ReadFile(first.State.KeyPath)

	// The setup alias hits the same shared operation and must not regenerate.
	out.Reset()
	errb.Reset()
	if code := Run([]string{"setup"}, &out, &errb); code != 0 {
		t.Fatalf("second onboard exit = %d stderr = %q", code, errb.String())
	}
	if !strings.Contains(out.String(), "already onboarded") {
		t.Fatalf("second output = %q", out.String())
	}
	key2, _ := os.ReadFile(first.State.KeyPath)
	if string(key) != string(key2) {
		t.Fatal("onboarding regenerated the existing key")
	}
	if g, err := config.LoadGlobal(); err != nil || g.Sign.PublicKey == "" || g.Sign.Key == "" {
		t.Fatalf("global sign config = %+v err=%v", g.Sign, err)
	}
}

func TestOnboardCLIUsage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := Run([]string{"onboard", "extra"}, &out, &errb); code != 2 {
		t.Fatalf("exit = %d", code)
	}
}
