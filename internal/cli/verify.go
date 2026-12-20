package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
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

func runVerify(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args, "--tag")
	fsx := flag.NewFlagSet("verify", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	tagFlag := fsx.String("tag", "", "tag to verify")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	projectArg := ""
	if fsx.NArg() > 0 {
		projectArg = fsx.Arg(0)
	}
	dir, err := resolveProjectPath(projectArg)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	p, err := config.LoadProject(dir)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	g, err := config.LoadGlobal()
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	tag := *tagFlag
	if tag == "" {
		repo, err := detect.Repo(dir)
		if err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
		tag = latestTag(repo.Tags)
	}
	if tag == "-" {
		fmt.Fprintln(stderr, "ship: no tag to verify")
		return 1
	}
	prov, err := provider.New(p.Forge)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	ctx := context.Background()
	if err := prov.AuthStatus(ctx); err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	names, err := prov.ListAssets(ctx, p.Owner, p.Repo, tag)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	tmp, err := os.MkdirTemp("", "ship-verify-")
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	for _, n := range names {
		if err := prov.DownloadAsset(ctx, p.Owner, p.Repo, tag, n, tmp); err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
	}
	sums := filepath.Join(tmp, "checksums.txt")
	if err := (sign.Signer{PublicKey: g.Sign.PublicKey}).Verify(ctx, sums); err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	b, err := os.ReadFile(sums)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		f, err := os.Open(filepath.Join(tmp, fields[1]))
		if err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
		h := sha256.New()
		io.Copy(h, f)
		f.Close()
		if got := hex.EncodeToString(h.Sum(nil)); got != fields[0] {
			fmt.Fprintf(stderr, "ship: %s: checksum mismatch\n", fields[1])
			return 1
		}
	}
	fmt.Fprintf(stdout, "ok %s %s (%d assets)\n", p.Name, tag, len(names))
	return 0
}
