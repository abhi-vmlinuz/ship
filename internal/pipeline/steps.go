package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/artifact"
	"github.com/abhi-vmlinuz/ship/internal/pkgbuild"
	"github.com/abhi-vmlinuz/ship/internal/provider"
	"github.com/abhi-vmlinuz/ship/internal/sign"
	"github.com/abhi-vmlinuz/ship/internal/version"
)

// DefaultSteps is the release pipeline in order. Build and sign run before
// the tag is pushed, so a failed build leaves no tag behind.
func DefaultSteps() []Step {
	return []Step{PreflightStep(), BumpStep(), BuildStep(), PackageStep(), SignStep(), TagStep(), PublishStep()}
}

func logf(rc *Context, format string, args ...any) {
	if rc.Log != nil {
		fmt.Fprintf(rc.Log, format, args...)
	}
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	b, err := cmd.Output()
	return string(b), err
}

func gitRun(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	b, err := cmd.CombinedOutput()
	return string(b), err
}

// effectiveFormats is the run override, else the project's, default tar.gz.
func effectiveFormats(rc *Context) []string {
	if len(rc.Formats) > 0 {
		return rc.Formats
	}
	return rc.Project.Package.EffectiveFormats()
}

func PreflightStep() Step {
	return Step{Name: "preflight", Run: func(ctx context.Context, rc *Context) error {
		dir := rc.Project.Path
		if _, err := git(dir, "rev-parse", "--is-inside-work-tree"); err != nil {
			return fmt.Errorf("%s is not a git repository", dir)
		}
		branch, err := git(dir, "symbolic-ref", "--short", "HEAD")
		if err != nil || strings.TrimSpace(branch) == "" {
			return fmt.Errorf("detached HEAD: check out a branch before releasing")
		}
		if out, err := git(dir, "status", "--porcelain"); err != nil {
			return err
		} else if strings.TrimSpace(out) != "" {
			return fmt.Errorf("working tree is dirty: commit or stash first")
		}
		if _, err := git(dir, "rev-parse", "-q", "--verify", "refs/tags/"+rc.Tag); err == nil {
			return fmt.Errorf("tag %s already exists", rc.Tag)
		}
		if rc.Provider != nil {
			if err := rc.Provider.AuthStatus(ctx); err != nil {
				return err
			}
			exists, err := rc.Provider.ReleaseExists(ctx, rc.Project.Owner, rc.Project.Repo, rc.Tag)
			if err != nil {
				return err
			}
			if exists {
				return fmt.Errorf("release %s already exists", rc.Tag)
			}
		}
		for _, f := range effectiveFormats(rc) {
			if f == "tar.gz" {
				continue
			}
			if !pkgbuild.Supported(f) {
				return fmt.Errorf("unknown package format %q", f)
			}
			if tool := pkgbuild.Tool(f); tool != "" {
				if _, err := exec.LookPath(tool); err != nil {
					return fmt.Errorf("format %s needs %s on PATH", f, tool)
				}
			}
		}
		if ad, ok := adapter.Get(rc.Project.Build.Adapter); ok {
			if v, ok := ad.(adapter.TargetValidator); ok {
				for _, tg := range rc.Targets {
					if err := v.ValidateTarget(tg); err != nil {
						return err
					}
				}
			}
		}
		key := rc.Project.Sign.Key
		if key == "" {
			key = rc.Global.Sign.Key
		}
		if key == "" {
			return fmt.Errorf("no signing key configured")
		}
		if _, err := os.Stat(key); err != nil {
			return fmt.Errorf("signing key: %w", err)
		}
		return nil
	}}
}

func BumpStep() Step {
	return Step{Name: "bump", Run: func(ctx context.Context, rc *Context) error {
		if len(rc.Project.Version.Files) == 0 {
			return nil
		}
		if rc.DryRun {
			for _, vf := range rc.Project.Version.Files {
				logf(rc, "would bump %s to %s\n", vf.Path, rc.Version)
			}
			return nil
		}
		for _, vf := range rc.Project.Version.Files {
			if err := version.BumpIn(filepath.Join(rc.Project.Path, vf.Path), vf.Section, vf.Pattern, rc.Version); err != nil {
				return err
			}
			logf(rc, "bumped %s to %s\n", vf.Path, rc.Version)
		}
		if rc.NoCommit {
			return nil
		}
		if out, err := git(rc.Project.Path, "status", "--porcelain"); err == nil && strings.TrimSpace(out) == "" {
			return nil
		}
		if out, err := gitRun(rc.Project.Path, "add", "-A"); err != nil {
			return fmt.Errorf("git add: %v: %s", err, out)
		}
		if out, err := gitRun(rc.Project.Path, "commit", "-m", "chore(release): "+rc.Tag); err != nil {
			return fmt.Errorf("git commit: %v: %s", err, out)
		}
		return nil
	}}
}

func BuildStep() Step {
	return Step{Name: "build", Run: func(ctx context.Context, rc *Context) error {
		ad, ok := adapter.Get(rc.Project.Build.Adapter)
		if rc.Project.Build.Command != "" {
			ad, ok = adapter.Get("generic")
		}
		if !ok {
			return fmt.Errorf("unknown adapter %q", rc.Project.Build.Adapter)
		}
		rc.Artifacts = map[string][]adapter.Artifact{}
		for _, t := range rc.Targets {
			if rc.DryRun {
				logf(rc, "would build %s for %s\n", rc.Project.Name, t)
				continue
			}
			outDir := filepath.Join(rc.WorkDir, t.String())
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			arts, err := ad.Build(ctx, adapter.BuildRequest{Project: rc.Project, Target: t, Version: rc.Version, OutDir: outDir})
			if err != nil {
				return err
			}
			rc.Artifacts[t.String()] = arts
			for _, a := range arts {
				logf(rc, "built %s for %s\n", a.Name, t)
			}
		}
		return nil
	}}
}

// payloadEntries expands configured payload paths, directories included.
func payloadEntries(projectPath string, files []string) ([]artifact.Entry, error) {
	var entries []artifact.Entry
	for _, pl := range files {
		src := filepath.Join(projectPath, pl)
		info, err := os.Stat(src)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			entries = append(entries, artifact.Entry{Source: src, Name: filepath.ToSlash(pl)})
			continue
		}
		err = filepath.WalkDir(src, func(path string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			rel, err := filepath.Rel(src, path)
			if err != nil {
				return err
			}
			entries = append(entries, artifact.Entry{Source: path, Name: filepath.ToSlash(filepath.Join(pl, rel))})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return entries, nil
}

func PackageStep() Step {
	return Step{Name: "package", Run: func(ctx context.Context, rc *Context) error {
		payload, err := payloadEntries(rc.Project.Path, rc.Project.Payload.Files)
		if err != nil {
			return err
		}
		for _, t := range rc.Targets {
			arts := rc.Artifacts[t.String()]
			if len(arts) == 0 {
				if rc.DryRun {
					logf(rc, "would archive %s_%s_%s_%s.tar.gz\n", rc.Project.Name, rc.Version, t.OS, t.Arch)
					continue
				}
				return fmt.Errorf("no artifacts for target %s", t)
			}
			perBin := rc.Project.Build.Asset == "per-bin"
			groups := [][]adapter.Artifact{arts}
			if perBin {
				groups = groups[:0]
				for _, a := range arts {
					groups = append(groups, []adapter.Artifact{a})
				}
			}
			for gi, group := range groups {
				root := fmt.Sprintf("%s_%s_%s_%s", rc.Project.Name, rc.Version, t.OS, t.Arch)
				if perBin {
					root = fmt.Sprintf("%s_%s_%s_%s", group[0].Name, rc.Version, t.OS, t.Arch)
				}
				entries := make([]artifact.Entry, 0, len(group)+len(payload))
				for _, a := range group {
					entries = append(entries, artifact.Entry{Source: a.Path, Name: a.Name})
				}
				if !perBin || gi == 0 {
					entries = append(entries, payload...)
				}
				dest := filepath.Join(rc.WorkDir, root+".tar.gz")
				if rc.DryRun {
					logf(rc, "would archive %s\n", dest)
					continue
				}
				if err := artifact.Archive(dest, root, entries); err != nil {
					return err
				}
				logf(rc, "packaged %s\n", filepath.Base(dest))
				rc.Assets = append(rc.Assets, dest)
			}
		}
		for _, f := range effectiveFormats(rc) {
			if f == "tar.gz" {
				continue
			}
			for _, tg := range rc.Targets {
				arts := rc.Artifacts[tg.String()]
				if len(arts) == 0 {
					continue
				}
				if rc.DryRun {
					logf(rc, "would build %s for %s\n", f, tg)
					continue
				}
				path, err := pkgbuild.Build(f, pkgbuild.Input{
					Name: rc.Project.Name, Version: rc.Version, Arch: tg.Arch,
					BinaryPath: arts[0].Path, OutDir: rc.WorkDir,
					Maintainer: rc.Project.Package.Maintainer, Description: rc.Project.Package.Description,
					License: rc.Project.Package.License, Homepage: rc.Project.Package.Homepage,
				})
				var skip *pkgbuild.SkipError
				if errors.As(err, &skip) {
					logf(rc, "skipped %s for %s: %v\n", f, tg, skip)
					continue
				}
				if err != nil {
					return fmt.Errorf("%s: %w", f, err)
				}
				logf(rc, "packaged %s\n", filepath.Base(path))
				rc.Assets = append(rc.Assets, path)
			}
		}
		sort.Strings(rc.Assets)
		if rc.Journal != nil {
			rc.Journal.Assets = rc.Assets
		}
		return nil
	}}
}

func SignStep() Step {
	return Step{Name: "sign", Run: func(ctx context.Context, rc *Context) error {
		if rc.DryRun {
			logf(rc, "would sign checksums.txt\n")
			return nil
		}
		if len(rc.Assets) == 0 {
			return fmt.Errorf("sign: no assets to checksum (package first, or resume from the journal)")
		}
		sums, err := artifact.Checksums(rc.Assets)
		if err != nil {
			return err
		}
		path := filepath.Join(rc.WorkDir, "checksums.txt")
		if err := os.WriteFile(path, sums, 0o644); err != nil {
			return err
		}
		key := rc.Project.Sign.Key
		if key == "" {
			key = rc.Global.Sign.Key
		}
		s := sign.Signer{Key: key, PublicKey: rc.Global.Sign.PublicKey}
		if err := s.Sign(ctx, path); err != nil {
			return err
		}
		logf(rc, "signed checksums.txt\n")
		rc.Assets = append(rc.Assets, path, path+".minisig")
		if rc.Journal != nil {
			rc.Journal.Assets = rc.Assets
		}
		return nil
	}}
}

func TagStep() Step {
	return Step{Name: "tag", Run: func(ctx context.Context, rc *Context) error {
		dir := rc.Project.Path
		if rc.DryRun {
			logf(rc, "would tag %s and push branch + tag\n", rc.Tag)
			return nil
		}
		if key, err := git(dir, "config", "user.signingkey"); err != nil || strings.TrimSpace(key) == "" {
			logf(rc, "warning: no tag signing key configured, creating annotated tag\n")
			if out, err := gitRun(dir, "tag", "-a", rc.Tag, "-m", rc.Tag); err != nil {
				return fmt.Errorf("git tag: %v: %s", err, out)
			}
		} else if out, err := gitRun(dir, "tag", "-s", rc.Tag, "-m", rc.Tag); err != nil {
			return fmt.Errorf("git tag: %v: %s", err, out)
		}
		branch, err := git(dir, "symbolic-ref", "--short", "HEAD")
		if err != nil {
			return err
		}
		if out, err := gitRun(dir, "push", "origin", strings.TrimSpace(branch)); err != nil {
			return fmt.Errorf("git push: %v: %s", err, out)
		}
		if out, err := gitRun(dir, "push", "origin", rc.Tag); err != nil {
			return fmt.Errorf("git push tag: %v: %s", err, out)
		}
		logf(rc, "tagged and pushed %s\n", rc.Tag)
		return nil
	}}
}

func PublishStep() Step {
	return Step{Name: "publish", Run: func(ctx context.Context, rc *Context) error {
		if rc.Provider == nil {
			return fmt.Errorf("publish: no provider configured")
		}
		if rc.DryRun {
			logf(rc, "would publish %s with %d assets\n", rc.Tag, len(rc.Assets))
			return nil
		}
		if len(rc.Assets) == 0 {
			return fmt.Errorf("publish: no assets (run package and sign first)")
		}
		r := provider.Release{
			Owner: rc.Project.Owner, Repo: rc.Project.Repo,
			Tag: rc.Tag, Title: rc.Tag, Notes: rc.Notes, Draft: rc.Draft,
		}
		exists, err := rc.Provider.ReleaseExists(ctx, r.Owner, r.Repo, r.Tag)
		if err != nil {
			return err
		}
		if !exists {
			if err := rc.Provider.CreateRelease(ctx, r); err != nil {
				return err
			}
		}
		for _, a := range rc.Assets {
			if err := rc.Provider.UploadAsset(ctx, rc.Project.Owner, rc.Project.Repo, rc.Tag, a); err != nil {
				return err
			}
			logf(rc, "uploaded %s\n", filepath.Base(a))
		}
		logf(rc, "published %s (%d assets)\n", rc.Tag, len(rc.Assets))
		return nil
	}}
}
