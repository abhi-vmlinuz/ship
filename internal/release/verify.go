package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
	"github.com/abhi-vmlinuz/ship/internal/provider"
	"github.com/abhi-vmlinuz/ship/internal/sign"
)

// VerifyOptions configures one verification.
type VerifyOptions struct {
	Dir string
	Tag string
	Log io.Writer
}

// Verify downloads a published release and checks its signature and checksums.
// It returns a one-line summary.
func Verify(ctx context.Context, opts VerifyOptions) (string, error) {
	logf(opts.Log, "verifying %s\n", opts.Dir)
	p, err := config.LoadProject(opts.Dir)
	if err != nil {
		return "", err
	}
	g, err := config.LoadGlobal()
	if err != nil {
		return "", err
	}
	tag := opts.Tag
	if tag == "" {
		repo, err := detect.Repo(opts.Dir)
		if err != nil {
			return "", err
		}
		tag = LatestTag(repo.Tags)
	}
	if tag == "-" {
		return "", fmt.Errorf("no tag to verify")
	}
	prov, err := provider.New(p.Forge)
	if err != nil {
		return "", err
	}
	if err := prov.AuthStatus(ctx); err != nil {
		return "", err
	}
	names, err := prov.ListAssets(ctx, p.Owner, p.Repo, tag)
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "ship-verify-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	for _, n := range names {
		logf(opts.Log, "downloading %s\n", n)
		if err := prov.DownloadAsset(ctx, p.Owner, p.Repo, tag, n, tmp); err != nil {
			return "", err
		}
	}
	sums := filepath.Join(tmp, "checksums.txt")
	if err := sign.VerifyMinisignFile(sums, sums+".minisig", g.Sign.PublicKey); err != nil {
		return "", err
	}
	logf(opts.Log, "signature ok\n")
	b, err := os.ReadFile(sums)
	if err != nil {
		return "", err
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(strings.TrimRight(string(b), "\r\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return "", fmt.Errorf("checksums.txt: malformed line %q", line)
		}
		want, name := strings.ToLower(fields[0]), fields[1]
		if len(want) != sha256.Size*2 {
			return "", fmt.Errorf("checksums.txt: invalid sha256 for %q", name)
		}
		if _, err := hex.DecodeString(want); err != nil {
			return "", fmt.Errorf("checksums.txt: invalid sha256 for %q", name)
		}
		if name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
			return "", fmt.Errorf("checksums.txt: invalid asset name %q", name)
		}
		if listed[name] {
			return "", fmt.Errorf("checksums.txt: duplicate entry %q", name)
		}
		listed[name] = true
		f, err := os.Open(filepath.Join(tmp, name))
		if err != nil {
			return "", fmt.Errorf("checksums.txt lists %s but it was not downloaded: %w", name, err)
		}
		h := sha256.New()
		_, copyErr := io.Copy(h, f)
		f.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if got := hex.EncodeToString(h.Sum(nil)); got != want {
			return "", fmt.Errorf("%s: checksum mismatch", name)
		}
	}
	for _, name := range names {
		if name == "checksums.txt" || name == "checksums.txt.minisig" {
			continue
		}
		if !listed[name] {
			return "", fmt.Errorf("asset %s is not listed in checksums.txt", name)
		}
	}
	return fmt.Sprintf("ok %s %s (%d assets)", p.Name, tag, len(names)), nil
}
