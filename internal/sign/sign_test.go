package sign

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// stubMinisign puts a fake minisign on PATH that logs its args.
func stubMinisign(t *testing.T, exit int) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "log")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$MINISIGN_LOG"
for last; do :; done
echo fake > "$last.minisig"
exit ` + strconv.Itoa(exit) + "\n"
	os.WriteFile(filepath.Join(bin, "minisign"), []byte(script), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("MINISIGN_LOG", log)
	return log
}

func TestSignInvokesMinisign(t *testing.T) {
	log := stubMinisign(t, 0)
	f := filepath.Join(t.TempDir(), "checksums.txt")
	os.WriteFile(f, []byte("x"), 0o644)

	s := Signer{Key: "/k/minisign.key", PublicKey: "/k/minisign.pub"}
	if err := s.Sign(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "-S") || !strings.Contains(string(b), f) {
		t.Fatalf("log = %q", b)
	}
	if !strings.Contains(string(b), "-x "+f+".minisig") {
		t.Fatalf("signature name not pinned: %q", b)
	}
}

func TestSignErrorPropagates(t *testing.T) {
	stubMinisign(t, 1)
	f := filepath.Join(t.TempDir(), "checksums.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	if err := (Signer{Key: "/k/minisign.key"}).Sign(context.Background(), f); err == nil {
		t.Fatal("want error")
	}
}

func TestVerifyInvokesMinisignWithPublicKey(t *testing.T) {
	log := stubMinisign(t, 0)
	f := filepath.Join(t.TempDir(), "checksums.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	if err := (Signer{PublicKey: "/k/minisign.pub"}).Verify(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "-V") || !strings.Contains(string(b), "/k/minisign.pub") {
		t.Fatalf("log = %q", b)
	}
}
