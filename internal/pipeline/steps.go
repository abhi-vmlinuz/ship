package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/artifact"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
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
		tagExists := false
		if _, err := git(dir, "rev-parse", "-q", "--verify", "refs/tags/"+rc.Tag); err == nil {
			tagExists = true
		}
		releaseExists := false
		if rc.Provider != nil {
			if err := rc.Provider.AuthStatus(ctx); err != nil {
				return err
			}
			exists, err := rc.Provider.ReleaseExists(ctx, rc.Project.Owner, rc.Project.Repo, rc.Tag)
			if err != nil {
				return err
			}
			releaseExists = exists
		}
		if rc.Retag {
			if !tagExists && !releaseExists {
				return fmt.Errorf("tag %s does not exist to retag", rc.Tag)
			}
		} else {
			if tagExists {
				return fmt.Errorf("tag %s already exists", rc.Tag)
			}
			if releaseExists {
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
		if err := validateTargets(rc); err != nil {
			return err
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

// validateTargets checks every target against the adapters that will build it.
func validateTargets(rc *Context) error {
	checked := map[string]bool{}
	check := func(name string, ad adapter.Adapter) error {
		v, ok := ad.(adapter.TargetValidator)
		if !ok {
			return nil
		}
		for _, tg := range rc.Targets {
			key := name + "|" + tg.String()
			if checked[key] {
				continue
			}
			checked[key] = true
			if err := v.ValidateTarget(tg); err != nil {
				return err
			}
		}
		return nil
	}
	if len(rc.Project.Components) > 0 {
		for _, c := range rc.Project.Components {
			ad, ok := adapter.Get(c.Adapter)
			if !ok {
				return fmt.Errorf("component %s: unknown adapter %q", c.Name, c.Adapter)
			}
			if _, err := os.Stat(filepath.Join(rc.Project.Path, c.Path)); err != nil {
				return fmt.Errorf("component %s: %w", c.Name, err)
			}
			if err := check(c.Adapter, ad); err != nil {
				return fmt.Errorf("component %s: %w", c.Name, err)
			}
		}
		return nil
	}
	if ad, ok := adapter.Get(rc.Project.Build.Adapter); ok {
		return check(rc.Project.Build.Adapter, ad)
	}
	return nil
}

func BumpStep() Step {
	return Step{Name: "bump", Run: func(ctx context.Context, rc *Context) error {
		files := rc.Project.Version.Files
		if len(files) == 0 {
			return Skip("no version files configured")
		}
		want := strings.TrimPrefix(rc.Version, "v")
		already := map[int]bool{}
		pending := 0
		for i, vf := range files {
			cur, err := version.ReadIn(filepath.Join(rc.Project.Path, vf.Path), vf.Section, vf.Pattern)
			if err != nil {
				return err
			}
			if strings.TrimPrefix(cur, "v") == want {
				already[i] = true
				continue
			}
			pending++
		}
		if pending == 0 {
			return Skip("already at " + want)
		}
		if rc.DryRun {
			for i, vf := range files {
				if already[i] {
					logf(rc, "would skip %s (already at %s)\n", vf.Path, want)
				} else {
					logf(rc, "would bump %s to %s\n", vf.Path, rc.Version)
				}
			}
			return nil
		}
		for i, vf := range files {
			if already[i] {
				logf(rc, "skipped %s (already at %s)\n", vf.Path, want)
				continue
			}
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

type buildUnit struct {
	name    string
	project config.Project
	adapter adapter.Adapter
}

func buildUnits(rc *Context) ([]buildUnit, error) {
	if len(rc.Project.Components) == 0 {
		adapterName := rc.Project.Build.Adapter
		if rc.Project.Build.Command != "" {
			adapterName = "generic"
		}
		ad, ok := adapter.Get(adapterName)
		if !ok {
			return nil, fmt.Errorf("unknown adapter %q", rc.Project.Build.Adapter)
		}
		return []buildUnit{{name: rc.Project.Name, project: rc.Project, adapter: ad}}, nil
	}
	units := make([]buildUnit, 0, len(rc.Project.Components))
	for _, c := range rc.Project.Components {
		adapterName := c.Adapter
		if c.Command != "" {
			adapterName = "generic"
		}
		ad, ok := adapter.Get(adapterName)
		if !ok {
			return nil, fmt.Errorf("component %s: unknown adapter %q", c.Name, c.Adapter)
		}
		sub := rc.Project
		sub.Path = filepath.Join(rc.Project.Path, c.Path)
		sub.Build = rc.Project.Build
		sub.Build.Adapter = adapterName
		sub.Build.Bins = c.Bins
		sub.Build.Command = c.Command
		sub.Build.Env = append(append([]string{}, rc.Project.Build.Env...), c.Env...)
		units = append(units, buildUnit{name: c.Name, project: sub, adapter: ad})
	}
	return units, nil
}

func BuildStep() Step {
	return Step{Name: "build", Run: func(ctx context.Context, rc *Context) error {
		units, err := buildUnits(rc)
		if err != nil {
			return err
		}
		rc.Artifacts = map[string][]adapter.Artifact{}
		for _, t := range rc.Targets {
			seen := map[string]bool{}
			for _, u := range units {
				if rc.DryRun {
					logf(rc, "would build %s for %s\n", u.name, t)
					continue
				}
				outDir := filepath.Join(rc.WorkDir, t.String())
				if len(rc.Project.Components) > 0 {
					outDir = filepath.Join(outDir, u.name)
				}
				if err := os.MkdirAll(outDir, 0o755); err != nil {
					return err
				}
				arts, err := u.adapter.Build(ctx, adapter.BuildRequest{Project: u.project, Target: t, Version: rc.Version, OutDir: outDir})
				if err != nil {
					if len(units) > 1 {
						return fmt.Errorf("%s: %w", u.name, err)
					}
					return err
				}
				for _, a := range arts {
					if seen[a.Name] {
						return fmt.Errorf("duplicate artifact %q from component %s", a.Name, u.name)
					}
					seen[a.Name] = true
				}
				rc.Artifacts[t.String()] = append(rc.Artifacts[t.String()], arts...)
				for _, a := range arts {
					logf(rc, "built %s for %s\n", a.Name, t)
				}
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

func copyArtifact(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, 0o755)
}

func PackageStep() Step {
	return Step{Name: "package", Run: func(ctx context.Context, rc *Context) error {
		payload, err := payloadEntries(rc.Project.Path, rc.Project.Payload.Files)
		if err != nil {
			return err
		}
		flat := rc.Project.Build.Asset == "flat"
		for _, t := range rc.Targets {
			arts := rc.Artifacts[t.String()]
			if flat {
				if len(arts) == 0 {
					if rc.DryRun {
						logf(rc, "would package flat binaries for %s\n", t)
						continue
					}
					return fmt.Errorf("no artifacts for target %s", t)
				}
				for _, a := range arts {
					dest := filepath.Join(rc.WorkDir, fmt.Sprintf("%s-%s-%s", a.Name, t.OS, t.Arch))
					if rc.DryRun {
						logf(rc, "would package %s\n", filepath.Base(dest))
						continue
					}
					if err := copyArtifact(a.Path, dest); err != nil {
						return err
					}
					logf(rc, "packaged %s\n", filepath.Base(dest))
					rc.Assets = append(rc.Assets, dest)
				}
				continue
			}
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
				for _, a := range arts {
					if rc.DryRun {
						logf(rc, "would build %s for %s (%s)\n", f, tg, a.Name)
						continue
					}
					resolved, err := pkgbuild.ResolvePackage(rc.Project.Path, a.Name, pkgbuild.SpecFromConfig(rc.Project.Package))
					if err != nil {
						return fmt.Errorf("%s: %w", f, err)
					}
					path, err := pkgbuild.Build(f, pkgbuild.Input{
						Name: a.Name, Version: rc.Version, Arch: tg.Arch,
						BinaryPath: a.Path, OutDir: rc.WorkDir,
						Maintainer: rc.Project.Package.Maintainer, Description: rc.Project.Package.Description,
						License: rc.Project.Package.License, Homepage: rc.Project.Package.Homepage,
						Extras: resolved.Extras, Scripts: resolved.Scripts,
						Group: resolved.Group, User: resolved.User,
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

// pushRemote picks the remote whose URL matches the project's forge, falling
// back to origin (repos with both GitLab and GitHub remotes).
func pushRemote(dir, forge string) string {
	if forge != "" {
		if out, err := git(dir, "remote", "-v"); err == nil {
			for _, line := range strings.Split(out, "\n") {
				fields := strings.Fields(line)
				if len(fields) < 2 {
					continue
				}
				if f, _, _, err := detect.ParseRemote(fields[1]); err == nil && f == forge {
					return fields[0]
				}
			}
		}
	}
	return "origin"
}

func TagStep() Step {
	return Step{Name: "tag", Run: func(ctx context.Context, rc *Context) error {
		dir := rc.Project.Path
		remote := pushRemote(dir, rc.Project.Forge)
		if rc.DryRun {
			if rc.Retag {
				logf(rc, "would move tag %s to HEAD, force-push it to %s and overwrite its assets\n", rc.Tag, remote)
			} else {
				logf(rc, "would tag %s and push branch + tag to %s\n", rc.Tag, remote)
			}
			return nil
		}
		tagArgs := []string{"tag"}
		if rc.Retag {
			tagArgs = append(tagArgs, "-f")
		}
		if key, err := git(dir, "config", "user.signingkey"); err != nil || strings.TrimSpace(key) == "" {
			logf(rc, "warning: no tag signing key configured, creating annotated tag\n")
			tagArgs = append(tagArgs, "-a", rc.Tag, "-m", rc.Tag)
		} else {
			tagArgs = append(tagArgs, "-s", rc.Tag, "-m", rc.Tag)
		}
		if out, err := gitRun(dir, tagArgs...); err != nil {
			return fmt.Errorf("git tag: %v: %s", err, out)
		}
		branch, err := git(dir, "symbolic-ref", "--short", "HEAD")
		if err != nil {
			return err
		}
		if out, err := gitRun(dir, "push", remote, strings.TrimSpace(branch)); err != nil {
			return fmt.Errorf("git push: %v: %s", err, out)
		}
		pushArgs := []string{"push"}
		if rc.Retag {
			pushArgs = append(pushArgs, "--force")
		}
		pushArgs = append(pushArgs, remote, rc.Tag)
		if out, err := gitRun(dir, pushArgs...); err != nil {
			return fmt.Errorf("git push tag: %v: %s", err, out)
		}
		verb := "tagged and pushed"
		if rc.Retag {
			verb = "moved and force-pushed"
		}
		logf(rc, "%s %s to %s\n", verb, rc.Tag, remote)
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
			if rc.Retag && rc.UpdateNotes {
				logf(rc, "would update release notes for %s\n", rc.Tag)
			}
			return nil
		}
		if len(rc.Assets) == 0 {
			return fmt.Errorf("publish: no assets (run package and sign first)")
		}
		r := provider.Release{
			Owner: rc.Project.Owner, Repo: rc.Project.Repo,
			Tag: rc.Tag, Title: rc.Tag, Notes: rc.Notes, Draft: rc.Draft, Prerelease: rc.Prerelease,
		}
		exists, err := rc.Provider.ReleaseExists(ctx, r.Owner, r.Repo, r.Tag)
		if err != nil {
			return err
		}
		if !exists {
			if err := rc.Provider.CreateRelease(ctx, r); err != nil {
				return err
			}
		} else if rc.Retag && rc.UpdateNotes {
			if err := rc.Provider.EditRelease(ctx, r.Owner, r.Repo, r.Tag, r.Notes); err != nil {
				return err
			}
			logf(rc, "updated release notes for %s\n", r.Tag)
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
