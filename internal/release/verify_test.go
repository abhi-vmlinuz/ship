package release

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"golang.org/x/crypto/blake2b"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/provider"
)

type verifyFakeProvider struct {
	assets map[string][]byte
}

func (f *verifyFakeProvider) Name() string                     { return "fakeverify" }
func (f *verifyFakeProvider) AuthStatus(context.Context) error { return nil }
func (f *verifyFakeProvider) ReleaseExists(context.Context, string, string, string) (bool, error) {
	return true, nil
}
func (f *verifyFakeProvider) CreateRelease(context.Context, provider.Release) error { return nil }
func (f *verifyFakeProvider) EditRelease(context.Context, string, string, string, string) error {
	return nil
}
func (f *verifyFakeProvider) UploadAsset(context.Context, string, string, string, string) error {
	return nil
}
func (f *verifyFakeProvider) ListAssets(context.Context, string, string, string) ([]string, error) {
	var names []string
	for n := range f.assets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}
func (f *verifyFakeProvider) DownloadAsset(_ context.Context, _, _, _, name, destDir string) error {
	b, ok := f.assets[name]
	if !ok {
		return fmt.Errorf("missing asset %s", name)
	}
	return os.WriteFile(filepath.Join(destDir, name), b, 0o644)
}

func newVerifyFixture(t *testing.T, assetData map[string][]byte) (*verifyFakeProvider, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var keyID [8]byte
	rand.Read(keyID[:])
	raw := append([]byte{'E', 'd'}, keyID[:]...)
	raw = append(raw, pub...)
	pubKey := base64.StdEncoding.EncodeToString(raw)

	var names []string
	for n := range assetData {
		names = append(names, n)
	}
	sort.Strings(names)
	var sums strings.Builder
	for _, n := range names {
		h := sha256.Sum256(assetData[n])
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(h[:]), n)
	}
	msg := []byte(sums.String())
	assets := map[string][]byte{}
	for k, v := range assetData {
		assets[k] = v
	}
	assets["checksums.txt"] = msg
	assets["checksums.txt.minisig"] = signTestMinisign(t, msg, priv, keyID)
	return &verifyFakeProvider{assets: assets}, pubKey
}

func signTestMinisign(t *testing.T, message []byte, priv ed25519.PrivateKey, keyID [8]byte) []byte {
	t.Helper()
	h, _ := blake2b.New512(nil)
	h.Write(message)
	sig := ed25519.Sign(priv, h.Sum(nil))
	trusted := "timestamp:1\tfile:checksums.txt\thashed"
	global := ed25519.Sign(priv, append(append([]byte{}, sig...), []byte(trusted)...))
	line := append([]byte{'E', 'D'}, keyID[:]...)
	line = append(line, sig...)
	var b strings.Builder
	b.WriteString("untrusted comment: signature from test key\n")
	b.WriteString(base64.StdEncoding.EncodeToString(line) + "\n")
	b.WriteString("trusted comment: " + trusted + "\n")
	b.WriteString(base64.StdEncoding.EncodeToString(global) + "\n")
	return []byte(b.String())
}

func setupVerifyProject(t *testing.T, pubKey string, fake *verifyFakeProvider) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	// Ensure verification never shells out to an external minisign binary.
	t.Setenv("PATH", t.TempDir())
	g := config.DefaultGlobal()
	g.Sign.PublicKey = pubKey
	if err := config.SaveGlobal(g); err != nil {
		t.Fatal(err)
	}
	provider.Register("fakeverify", func() provider.Provider { return fake })
	repo := t.TempDir()
	if err := config.SaveProject(repo, config.Project{Name: "demo", Forge: "fakeverify", Owner: "o", Repo: "r"}); err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestVerifyValidReleaseUsesNativeMinisign(t *testing.T) {
	fake, pubKey := newVerifyFixture(t, map[string][]byte{"demo_0.1.0_linux_amd64.tar.gz": []byte("archive")})
	repo := setupVerifyProject(t, pubKey, fake)
	var log strings.Builder
	summary, err := Verify(context.Background(), VerifyOptions{Dir: repo, Tag: "v0.1.0", Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	if summary != "ok demo v0.1.0 (3 assets)" {
		t.Fatalf("summary = %q", summary)
	}
	if !strings.Contains(log.String(), "signature ok") {
		t.Fatalf("log = %q", log.String())
	}
}

func TestVerifyRejectsTamperedAssetOrSignature(t *testing.T) {
	fake, pubKey := newVerifyFixture(t, map[string][]byte{"demo_0.1.0_linux_amd64.tar.gz": []byte("archive")})
	repo := setupVerifyProject(t, pubKey, fake)
	fake.assets["demo_0.1.0_linux_amd64.tar.gz"] = []byte("tampered")
	if _, err := Verify(context.Background(), VerifyOptions{Dir: repo, Tag: "v0.1.0"}); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("tampered asset error = %v", err)
	}

	fake, pubKey = newVerifyFixture(t, map[string][]byte{"demo_0.1.0_linux_amd64.tar.gz": []byte("archive")})
	repo = setupVerifyProject(t, pubKey, fake)
	fake.assets["checksums.txt.minisig"] = []byte(strings.Replace(string(fake.assets["checksums.txt.minisig"]), "timestamp:1", "timestamp:2", 1))
	if _, err := Verify(context.Background(), VerifyOptions{Dir: repo, Tag: "v0.1.0"}); err == nil || !strings.Contains(err.Error(), "trusted comment") {
		t.Fatalf("tampered signature error = %v", err)
	}
}

func TestVerifyRejectsUnlistedAsset(t *testing.T) {
	fake, pubKey := newVerifyFixture(t, map[string][]byte{"demo_0.1.0_linux_amd64.tar.gz": []byte("archive")})
	fake.assets["extra.bin"] = []byte("not in checksums")
	repo := setupVerifyProject(t, pubKey, fake)
	if _, err := Verify(context.Background(), VerifyOptions{Dir: repo, Tag: "v0.1.0"}); err == nil || !strings.Contains(err.Error(), "extra.bin") || !strings.Contains(err.Error(), "not listed") {
		t.Fatalf("unlisted asset error = %v", err)
	}
}

func TestVerifyRejectsUnsafeOrMalformedChecksumEntries(t *testing.T) {
	const asset = "demo_0.1.0_linux_amd64.tar.gz"
	actual := sha256.Sum256([]byte("archive"))
	sum := hex.EncodeToString(actual[:])
	cases := []struct {
		name string
		sums string
		want string
	}{
		{"traversal name", strings.Repeat("a", 64) + "  ../evil\n", "invalid asset name"},
		{"absolute name", strings.Repeat("a", 64) + "  /etc/passwd\n", "invalid asset name"},
		{"bad hash", "notahash  " + asset + "\n", "invalid sha256"},
		{"malformed line", "onlyonefield\n", "malformed line"},
		{"duplicate entry", sum + "  " + asset + "\n" + sum + "  " + asset + "\n", "duplicate entry"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake, pubKey := newVerifyFixtureWithSums(t, map[string][]byte{asset: []byte("archive")}, []byte(tc.sums))
			repo := setupVerifyProject(t, pubKey, fake)
			if _, err := Verify(context.Background(), VerifyOptions{Dir: repo, Tag: "v0.1.0"}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

// newVerifyFixtureWithSums signs explicit checksums content over the given
// assets.
func newVerifyFixtureWithSums(t *testing.T, assetData map[string][]byte, sums []byte) (*verifyFakeProvider, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var keyID [8]byte
	rand.Read(keyID[:])
	raw := append([]byte{'E', 'd'}, keyID[:]...)
	raw = append(raw, pub...)
	pubKey := base64.StdEncoding.EncodeToString(raw)
	assets := map[string][]byte{}
	for k, v := range assetData {
		assets[k] = v
	}
	assets["checksums.txt"] = sums
	assets["checksums.txt.minisig"] = signTestMinisign(t, sums, priv, keyID)
	return &verifyFakeProvider{assets: assets}, pubKey
}
