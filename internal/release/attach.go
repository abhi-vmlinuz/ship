package release

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/artifact"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/pkgbuild"
	"github.com/abhi-vmlinuz/ship/internal/provider"
	"github.com/abhi-vmlinuz/ship/internal/sign"
)

// AttachOptions configures Attach.
type AttachOptions struct {
	Dir       string
	Tag       string
	Formats   []string
	NotesFile string
	DryRun    bool
	Confirm   func(string) bool
	Log       io.Writer
}

// Attach builds additional package formats for an already published release,
// merges them into checksums.txt, re-signs it over every asset and uploads
// what changed. Binaries come from the released tarballs, so nothing is rebuilt
// from source.
func Attach(ctx context.Context, opts AttachOptions) (string, error) {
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
		tag, err = LatestJournalTag(p.Name)
		if err != nil {
			return "", err
		}
	}
	version := strings.TrimPrefix(tag, "v")

	prov, err := provider.New(p.Forge)
	if err != nil {
		return "", err
	}
	if err := prov.AuthStatus(ctx); err != nil {
		return "", err
	}
	exists, err := prov.ReleaseExists(ctx, p.Owner, p.Repo, tag)
	if err != nil {
		return "", err
	}
	if !exists {
		return tag, fmt.Errorf("release %s does not exist", tag)
	}

	formats := opts.Formats
	if len(formats) == 0 {
		formats = p.Package.EffectiveFormats()
	}
	var wanted []string
	for _, f := range formats {
		if f == "tar.gz" {
			continue
		}
		if !pkgbuild.Supported(f) {
			return tag, fmt.Errorf("unknown package format %q", f)
		}
		if tool := pkgbuild.Tool(f); tool != "" {
			if _, err := exec.LookPath(tool); err != nil {
				return tag, fmt.Errorf("format %s needs %s on PATH", f, tool)
			}
		}
		wanted = append(wanted, f)
	}
	var notes string
	hasNotes := opts.NotesFile != ""
	if hasNotes {
		b, err := os.ReadFile(opts.NotesFile)
		if err != nil {
			return tag, fmt.Errorf("notes file: %w", err)
		}
		notes = string(b)
	}
	if len(wanted) == 0 && !hasNotes {
		return tag, fmt.Errorf("no package formats requested")
	}
	if len(wanted) == 0 {
		if opts.Confirm != nil {
			if !opts.Confirm(fmt.Sprintf("edit release notes for %s? [y/N] ", tag)) {
				return tag, fmt.Errorf("aborted")
			}
		}
		if opts.DryRun {
			logf(opts.Log, "would edit release notes for %s from %s\n", tag, opts.NotesFile)
			return tag, nil
		}
		if err := prov.EditRelease(ctx, p.Owner, p.Repo, tag, notes); err != nil {
			return tag, err
		}
		logf(opts.Log, "updated release notes for %s\n", tag)
		return tag, nil
	}

	work := filepath.Join(config.StateDir(), p.Name, tag+"-attach")
	if err := os.MkdirAll(work, 0o755); err != nil {
		return tag, err
	}
	names, err := prov.ListAssets(ctx, p.Owner, p.Repo, tag)
	if err != nil {
		return tag, err
	}
	var existing []string
	for _, n := range names {
		if n == "checksums.txt" || n == "checksums.txt.minisig" {
			continue
		}
		dest := filepath.Join(work, n)
		if _, err := os.Stat(dest); err != nil {
			if opts.DryRun {
				logf(opts.Log, "would download %s\n", n)
			} else {
				logf(opts.Log, "downloading %s\n", n)
				if err := prov.DownloadAsset(ctx, p.Owner, p.Repo, tag, n, work); err != nil {
					return tag, err
				}
			}
		}
		existing = append(existing, dest)
	}

	if opts.Confirm != nil {
		if !opts.Confirm(fmt.Sprintf("attach %s to %s? [y/N] ", strings.Join(wanted, ","), tag)) {
			return tag, fmt.Errorf("aborted")
		}
	}

	// Binaries come from the published tarballs: <name>_<version>_<os>_<arch>.tar.gz.
	binaries := map[string]string{}
	for _, a := range existing {
		base := filepath.Base(a)
		prefix := p.Name + "_" + version + "_"
		if !strings.HasSuffix(base, ".tar.gz") || !strings.HasPrefix(base, prefix) {
			continue
		}
		target := strings.TrimSuffix(strings.TrimPrefix(base, prefix), ".tar.gz")
		extDir := filepath.Join(work, "extract", strings.TrimSuffix(base, ".tar.gz"))
		if _, err := os.Stat(extDir); err != nil {
			if opts.DryRun {
				continue
			}
			if _, err := artifact.Extract(extDir, a); err != nil {
				return tag, err
			}
		}
		for _, b := range p.Build.Bins {
			binName, _, _ := strings.Cut(b, "=")
			matches, _ := filepath.Glob(filepath.Join(extDir, "*", binName))
			if len(matches) == 0 {
				matches, _ = filepath.Glob(filepath.Join(extDir, binName))
			}
			if len(matches) > 0 {
				binaries[target] = matches[0]
				break
			}
		}
	}
	if len(binaries) == 0 && !opts.DryRun {
		return tag, fmt.Errorf("no released tarball found for %s %s", p.Name, tag)
	}

	var added []string
	for _, f := range wanted {
		for target, bin := range binaries {
			_, arch, _ := strings.Cut(target, "_")
			if opts.DryRun {
				logf(opts.Log, "would build %s for %s\n", f, target)
				continue
			}
			extras, err := pkgbuild.DiscoverExtras(p.Path, p.Name)
			if err != nil {
				return tag, fmt.Errorf("%s: %w", f, err)
			}
			path, err := pkgbuild.Build(f, pkgbuild.Input{
				Name: p.Name, Version: version, Arch: arch,
				BinaryPath: bin, OutDir: work,
				Maintainer: p.Package.Maintainer, Description: p.Package.Description,
				License: p.Package.License, Homepage: p.Package.Homepage,
				Extras: extras,
			})
			var skip *pkgbuild.SkipError
			if errors.As(err, &skip) {
				logf(opts.Log, "skipped %s for %s: %v\n", f, target, skip)
				continue
			}
			if err != nil {
				return tag, fmt.Errorf("%s: %w", f, err)
			}
			logf(opts.Log, "packaged %s\n", filepath.Base(path))
			added = append(added, path)
		}
	}
	if opts.DryRun {
		if hasNotes {
			logf(opts.Log, "would edit release notes for %s from %s\n", tag, opts.NotesFile)
		}
		return tag, nil
	}

	byName := map[string]string{}
	for _, a := range append(existing, added...) {
		byName[filepath.Base(a)] = a
	}
	all := make([]string, 0, len(byName))
	for _, a := range byName {
		all = append(all, a)
	}
	sums, err := artifact.Checksums(all)
	if err != nil {
		return tag, err
	}
	sumsPath := filepath.Join(work, "checksums.txt")
	if err := os.WriteFile(sumsPath, sums, 0o644); err != nil {
		return tag, err
	}
	os.Remove(sumsPath + ".minisig")
	key := p.Sign.Key
	if key == "" {
		key = g.Sign.Key
	}
	if err := (sign.Signer{Key: key, PublicKey: g.Sign.PublicKey}).Sign(ctx, sumsPath); err != nil {
		return tag, err
	}
	for _, a := range append(added, sumsPath, sumsPath+".minisig") {
		if err := prov.UploadAsset(ctx, p.Owner, p.Repo, tag, a); err != nil {
			return tag, err
		}
		logf(opts.Log, "uploaded %s\n", filepath.Base(a))
	}
	if hasNotes {
		if err := prov.EditRelease(ctx, p.Owner, p.Repo, tag, notes); err != nil {
			return tag, err
		}
		logf(opts.Log, "updated release notes for %s\n", tag)
	}
	return tag, nil
}
