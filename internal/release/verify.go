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
	if err := (sign.Signer{PublicKey: g.Sign.PublicKey}).Verify(ctx, sums); err != nil {
		return "", err
	}
	logf(opts.Log, "signature ok\n")
	b, err := os.ReadFile(sums)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		f, err := os.Open(filepath.Join(tmp, fields[1]))
		if err != nil {
			return "", err
		}
		h := sha256.New()
		io.Copy(h, f)
		f.Close()
		if got := hex.EncodeToString(h.Sum(nil)); got != fields[0] {
			return "", fmt.Errorf("%s: checksum mismatch", fields[1])
		}
	}
	return fmt.Sprintf("ok %s %s (%d assets)", p.Name, tag, len(names)), nil
}
