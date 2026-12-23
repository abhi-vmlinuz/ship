package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/blake2b"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

type testRelease struct {
	tag        string
	prerelease bool
	draft      bool
	assets     map[string][]byte
}

func (r testRelease) json(serverURL string) map[string]any {
	var assets []map[string]string
	for name := range r.assets {
		assets = append(assets, map[string]string{"name": name, "browser_download_url": serverURL + "/assets/" + name})
	}
	return map[string]any{"tag_name": r.tag, "prerelease": r.prerelease, "draft": r.draft, "assets": assets}
}

func testKeyPair(t *testing.T) (string, ed25519.PrivateKey, [8]byte) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var keyID [8]byte
	rand.Read(keyID[:])
	raw := append([]byte{'E', 'd'}, keyID[:]...)
	raw = append(raw, pub...)
	return base64.StdEncoding.EncodeToString(raw), priv, keyID
}

func minisignSign(t *testing.T, message []byte, priv ed25519.PrivateKey, keyID [8]byte) string {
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
	return b.String()
}

func fakeBinary(version string) []byte {
	return []byte("#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo \"ship " + version + "\"; exit 0; fi\nexit 1\n")
}

func tarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "ship_" + name + "/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "ship_" + name + "/ship", Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func releaseServer(t *testing.T, releases []testRelease, pubKey string, priv ed25519.PrivateKey, keyID [8]byte) *httptest.Server {
	t.Helper()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/me/app/releases":
			var out []map[string]any
			for _, rel := range releases {
				out = append(out, rel.json(server.URL))
			}
			json.NewEncoder(w).Encode(out)
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			name := strings.TrimPrefix(r.URL.Path, "/assets/")
			for _, rel := range releases {
				if b, ok := rel.assets[name]; ok {
					w.Write(b)
					return
				}
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func testClient(t *testing.T, server *httptest.Server, dest, current, pubKey string) *Client {
	t.Helper()
	return &Client{
		BaseURL: server.URL, Owner: "me", Repo: "app", Binary: "ship", Asset: "archive",
		PublicKey: pubKey, Channel: "stable", Current: current, Enabled: true, KeepBackup: true,
		Executable: dest, OS: "linux", Arch: "amd64", LockPath: filepath.Join(t.TempDir(), "update.lock"),
		DetectManaged: func(string) string { return "" },
		HealthCommand: []string{"--version"},
		Now:           func() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) },
	}
}

func signedReleaseAssets(t *testing.T, rel testRelease, binary []byte, priv ed25519.PrivateKey, keyID [8]byte) testRelease {
	t.Helper()
	version := strings.TrimPrefix(rel.tag, "v")
	archiveName := fmt.Sprintf("ship_%s_linux_amd64.tar.gz", version)
	archive := tarGz(t, version, binary)
	sum := sha256Hex(archive)
	checksums := []byte(sum + "  " + archiveName + "\n")
	rel.assets = map[string][]byte{
		archiveName:             archive,
		"checksums.txt":         checksums,
		"checksums.txt.minisig": []byte(minisignSign(t, checksums, priv, keyID)),
	}
	return rel
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum)
}

func TestResolveReleaseChannelAndSemver(t *testing.T) {
	pub, priv, keyID := testKeyPair(t)
	rel := func(tag string, pre bool) testRelease { return testRelease{tag: tag, prerelease: pre} }
	server := releaseServer(t, []testRelease{
		rel("v1.2.0", false), rel("v2.0.0-beta.1", true), rel("v1.3.0", false), {tag: "v9.0.0", draft: true},
	}, pub, priv, keyID)
	c := testClient(t, server, "/tmp/ship", "1.2.0", pub)
	got, err := c.resolveRelease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.TagName != "v1.3.0" {
		t.Fatalf("stable release = %s", got.TagName)
	}
	c.Channel = "beta"
	got, err = c.resolveRelease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.TagName != "v2.0.0-beta.1" {
		t.Fatalf("beta release = %s", got.TagName)
	}
}

func TestCheckCachesAndDetectsDowngrade(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	pub, priv, keyID := testKeyPair(t)
	server := releaseServer(t, []testRelease{{tag: "v1.0.0"}}, pub, priv, keyID)
	c := testClient(t, server, "/tmp/ship", "1.5.0", pub)
	res, err := c.RunCheck(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Available {
		t.Fatalf("older release must not be offered: %+v", res)
	}
	cached, err := LoadResult()
	if err != nil || cached.Latest != "v1.0.0" {
		t.Fatalf("cache = %+v err=%v", cached, err)
	}
}

func TestShouldCheckRespectsToggleChannelAndInterval(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	g := config.DefaultGlobal()
	if ShouldCheck(g, "0.1.0", now) {
		t.Fatal("auto_check defaults off")
	}
	g.Update.AutoCheck = true
	if !ShouldCheck(g, "0.1.0", now) {
		t.Fatal("first check should be due")
	}
	if err := SaveResult(CheckResult{CheckedAt: now.Add(-time.Hour).Format(time.RFC3339), Current: "0.1.0", Channel: "stable", Latest: "v0.1.0"}); err != nil {
		t.Fatal(err)
	}
	if ShouldCheck(g, "0.1.0", now) {
		t.Fatal("hourly-old cache is fresh for the daily interval")
	}
	g.Update.CheckInterval = "hourly"
	if !ShouldCheck(g, "0.1.0", now) {
		t.Fatal("hourly interval should expire the cache")
	}
	g.Update.CheckInterval = "daily"
	g.Update.Channel = "beta"
	if !ShouldCheck(g, "0.1.0", now) {
		t.Fatal("channel change should force a check")
	}
}

func TestInstallVerifiesReplacesAndRollsBack(t *testing.T) {
	pub, priv, keyID := testKeyPair(t)
	rel := signedReleaseAssets(t, testRelease{tag: "v2.0.0"}, fakeBinary("2.0.0"), priv, keyID)
	server := releaseServer(t, []testRelease{rel}, pub, priv, keyID)
	dest := filepath.Join(t.TempDir(), "ship")
	if err := os.WriteFile(dest, fakeBinary("1.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := testClient(t, server, dest, "1.0.0", pub)
	res, err := c.Install(context.Background())
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !res.Updated || res.To != "v2.0.0" {
		t.Fatalf("result = %+v", res)
	}
	b, _ := os.ReadFile(dest)
	if !strings.Contains(string(b), "2.0.0") {
		t.Fatalf("binary not replaced: %s", b)
	}
	if _, err := os.Stat(dest + ".prev"); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if _, err := c.Rollback(context.Background()); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	b, _ = os.ReadFile(dest)
	if !strings.Contains(string(b), "1.0.0") {
		t.Fatalf("rollback did not restore: %s", b)
	}
}

func TestInstallRefusesPackageManagedBinary(t *testing.T) {
	pub, priv, keyID := testKeyPair(t)
	rel := signedReleaseAssets(t, testRelease{tag: "v2.0.0"}, fakeBinary("2.0.0"), priv, keyID)
	server := releaseServer(t, []testRelease{rel}, pub, priv, keyID)
	dest := filepath.Join(t.TempDir(), "ship")
	os.WriteFile(dest, fakeBinary("1.0.0"), 0o755)
	c := testClient(t, server, dest, "1.0.0", pub)
	c.DetectManaged = func(string) string { return "rpm" }
	_, err := c.Install(context.Background())
	var managed *ManagedError
	if !errors.As(err, &managed) || managed.Manager != "rpm" {
		t.Fatalf("error = %v", err)
	}
	b, _ := os.ReadFile(dest)
	if !strings.Contains(string(b), "1.0.0") {
		t.Fatal("managed binary was modified")
	}
}

func TestInstallRejectsBadSignatureAndChecksum(t *testing.T) {
	pub, priv, keyID := testKeyPair(t)
	rel := signedReleaseAssets(t, testRelease{tag: "v2.0.0"}, fakeBinary("2.0.0"), priv, keyID)
	rel.assets["checksums.txt"] = []byte(strings.Repeat("0", 64) + "  ship_2.0.0_linux_amd64.tar.gz\n")
	server := releaseServer(t, []testRelease{rel}, pub, priv, keyID)
	dest := filepath.Join(t.TempDir(), "ship")
	os.WriteFile(dest, fakeBinary("1.0.0"), 0o755)
	c := testClient(t, server, dest, "1.0.0", pub)
	if _, err := c.Install(context.Background()); err == nil {
		t.Fatal("tampered checksums must fail")
	}
	b, _ := os.ReadFile(dest)
	if !strings.Contains(string(b), "1.0.0") {
		t.Fatal("failed install modified the binary")
	}
}

func TestShipPolicyMatchesCommittedConfig(t *testing.T) {
	p, err := config.LoadProject("../..")
	if err != nil {
		t.Fatal(err)
	}
	pol := PolicyFromProject(p)
	ship := ShipPolicy()
	if !pol.Enabled {
		t.Fatal("[update].enabled must be true for ship")
	}
	if pol.PublicKey != ship.PublicKey || pol.Owner != ship.Owner || pol.Repo != ship.Repo {
		t.Fatalf("ship.toml policy %+v does not match compiled policy %+v", pol, ship)
	}
	for _, want := range []string{pol.PublicKey, pol.Owner, pol.Repo} {
		if !strings.Contains(p.Version.LDFlags, want) {
			t.Fatalf("[version].ldflags does not inject %q: %s", want, p.Version.LDFlags)
		}
	}
}

func TestExtractBinaryRejectsEscapingAndDuplicateEntries(t *testing.T) {
	makeArchive := func(t *testing.T, entries [][2]string) string {
		t.Helper()
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		for _, e := range entries {
			name, body := e[0], e[1]
			if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
				t.Fatal(err)
			}
			tw.Write([]byte(body))
		}
		tw.Close()
		gz.Close()
		p := filepath.Join(t.TempDir(), "a.tar.gz")
		os.WriteFile(p, buf.Bytes(), 0o600)
		return p
	}
	if _, err := extractBinary(makeArchive(t, [][2]string{{"../ship", "x"}}), t.TempDir(), "ship"); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("traversal error = %v", err)
	}
	if _, err := extractBinary(makeArchive(t, [][2]string{{"a/ship", "x"}, {"b/ship", "y"}}), t.TempDir(), "ship"); err == nil || !strings.Contains(err.Error(), "multiple") {
		t.Fatalf("duplicate error = %v", err)
	}
	dest := t.TempDir()
	got, err := extractBinary(makeArchive(t, [][2]string{{"pkg/ship", "ok"}, {"pkg/README", "ignored"}}), dest, "ship")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(got); string(b) != "ok" {
		t.Fatalf("extracted = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dest, "README")); !os.IsNotExist(err) {
		t.Fatal("extractor wrote a non-binary entry")
	}
}

func TestDiscoverGitHubTokenPrefersEnvThenGh(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "env-token")
	t.Setenv("GH_TOKEN", "gh-env-token")
	if got := discoverGitHubToken(); got != "env-token" {
		t.Fatalf("GITHUB_TOKEN precedence = %q", got)
	}
	t.Setenv("GITHUB_TOKEN", "")
	if got := discoverGitHubToken(); got != "gh-env-token" {
		t.Fatalf("GH_TOKEN fallback = %q", got)
	}
	t.Setenv("GH_TOKEN", "")
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = \"auth\" ] && [ \"$2\" = \"token\" ]; then echo gh-cli-token; exit 0; fi\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if got := discoverGitHubToken(); got != "gh-cli-token" {
		t.Fatalf("gh auth token fallback = %q", got)
	}
	t.Setenv("PATH", t.TempDir())
	if got := discoverGitHubToken(); got != "" {
		t.Fatalf("missing gh should yield empty token, got %q", got)
	}
}

func TestShipClientSendsDiscoveredToken(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "secret-token")
	t.Setenv("GH_TOKEN", "")
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte("[]"))
	}))
	defer server.Close()
	c := ShipClient(config.DefaultGlobal(), "0.1.0")
	c.BaseURL = server.URL
	_, _ = c.Check(context.Background())
	if gotAuth != "Bearer secret-token" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
}

func TestRateLimitErrorIsActionable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "1798000000")
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"message":"API rate limit exceeded for 1.2.3.4."}`))
	}))
	defer server.Close()
	c := testClient(t, server, "/tmp/ship", "0.1.0", "pub")
	_, err := c.Check(context.Background())
	if err == nil {
		t.Fatal("expected rate-limit error")
	}
	for _, want := range []string{"rate limit exceeded", "resets", "GITHUB_TOKEN", "GH_TOKEN", "gh auth login"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("rate-limit error missing %q: %v", want, err)
		}
	}
}
