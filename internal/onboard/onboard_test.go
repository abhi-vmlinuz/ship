package onboard

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

const stubPublicKey = "RWSfUDYXItakmrwrk70dj0/vFBkzwKtaMFDa37nh4tzMJBeRkQAMxKM8"

func stubMinisign(t *testing.T) {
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
if [ -z "$pub" ] || [ -z "$key" ]; then
  echo "usage: minisign" >&2
  exit 2
fi
printf 'stub-secret\n' > "$key"
printf 'untrusted comment: minisign public key STUB\n%s\n' "` + stubPublicKey + `" > "$pub"
`
	path := filepath.Join(bin, "minisign")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

func TestRunCreatesOnceAndIsIdempotent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	stubMinisign(t)

	st, err := Inspect()
	if err != nil {
		t.Fatal(err)
	}
	if st.Done {
		t.Fatalf("fresh machine should not be onboarded: %+v", st)
	}
	if !strings.HasSuffix(st.KeyPath, filepath.Join("ship", "minisign.key")) {
		t.Fatalf("default key path = %q", st.KeyPath)
	}

	res, err := Run(context.Background())
	if err != nil {
		t.Fatalf("first onboarding: %v", err)
	}
	if !res.Created || !res.State.Done {
		t.Fatalf("first result = %+v", res)
	}
	g, err := config.LoadGlobal()
	if err != nil {
		t.Fatal(err)
	}
	if g.Sign.Key != res.State.KeyPath || g.Sign.PublicKey != stubPublicKey {
		t.Fatalf("global sign config = %+v", g.Sign)
	}
	info, err := os.Stat(res.State.KeyPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %o, want 600", info.Mode().Perm())
	}
	keyBefore, _ := os.ReadFile(res.State.KeyPath)
	cfgBefore, _ := os.ReadFile(res.State.ConfigPath)

	res2, err := Run(context.Background())
	if err != nil {
		t.Fatalf("second onboarding: %v", err)
	}
	if res2.Created || !res2.State.Done || !strings.Contains(res2.Message, "already onboarded") {
		t.Fatalf("second result = %+v", res2)
	}
	keyAfter, _ := os.ReadFile(res.State.KeyPath)
	cfgAfter, _ := os.ReadFile(res.State.ConfigPath)
	if string(keyBefore) != string(keyAfter) || string(cfgBefore) != string(cfgAfter) {
		t.Fatal("second onboarding changed key or config")
	}
}

func TestRunRefusesExistingKeyFilesAndPartialConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	stubMinisign(t)
	if err := os.MkdirAll(config.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(config.ConfigDir(), DefaultKeyName)
	if err := os.WriteFile(existing, []byte("do not overwrite"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background()); err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("existing key error = %v", err)
	}
	if b, _ := os.ReadFile(existing); string(b) != "do not overwrite" {
		t.Fatal("existing key was overwritten")
	}
	if err := os.Remove(existing); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveGlobal(config.Global{Sign: config.SignConfig{Key: existing}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background()); err == nil || !strings.Contains(err.Error(), "incomplete signing configuration") {
		t.Fatalf("partial config error = %v", err)
	}
}

func TestRunRequiresMinisign(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	if _, err := Run(context.Background()); err == nil || !strings.Contains(err.Error(), "minisign is required") {
		t.Fatalf("missing minisign error = %v", err)
	}
}
