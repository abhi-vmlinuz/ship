package release

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
	"github.com/abhi-vmlinuz/ship/internal/history"
	"github.com/abhi-vmlinuz/ship/internal/notes"
	"github.com/abhi-vmlinuz/ship/internal/pipeline"
	"github.com/abhi-vmlinuz/ship/internal/provider"
)

// Options configures one release run.
type Options struct {
	Dir         string
	Tag         string
	Bump        string
	Targets     string
	Formats     []string
	Pre         string // prerelease identifier override, e.g. beta
	Stable      bool   // ignore ship.toml prerelease and cut a final tag
	Draft       bool
	Retag       bool // move an existing tag to HEAD, force-push it and overwrite release assets
	DryRun      bool
	NotesFile   string
	Resume      bool
	PublishOnly bool
	NoCommit    bool
	// Confirm is asked before anything changes. nil means no prompt.
	Confirm func(prompt string) bool
	Log     io.Writer
}

// Result is what a finished run produced.
type Result struct {
	Project string
	Tag     string
	DryRun  bool
}

func logf(w io.Writer, format string, args ...any) {
	if w != nil {
		fmt.Fprintf(w, format, args...)
	}
}

// Run executes the release pipeline for one project.
func Run(ctx context.Context, opts Options) (Result, error) {
	var res Result
	if opts.Bump == "" {
		opts.Bump = "patch"
	}
	p, err := config.LoadProject(opts.Dir)
	if err != nil {
		return res, err
	}
	g, err := config.LoadGlobal()
	if err != nil {
		return res, err
	}

	tag, err := resolveReleaseTag(p, opts)
	if err != nil {
		return res, err
	}
	prerelease := semver.IsValid(tag) && semver.Prerelease(tag) != ""
	version := strings.TrimPrefix(tag, "v")
	res = Result{Project: p.Name, Tag: tag, DryRun: opts.DryRun}

	ad, _ := adapter.Get(p.Build.Adapter)
	targets, err := ResolveTargets(p.Build.Targets, g.Build.Targets, opts.Targets, ad)
	if err != nil {
		return res, err
	}

	var prov provider.Provider
	if p.Forge != "" {
		prov, err = provider.New(p.Forge)
		if err != nil && !opts.DryRun {
			return res, err
		}
	}

	jpath := pipeline.JournalPath(p.Name, tag)
	journal, err := pipeline.LoadJournal(jpath)
	if err != nil {
		return res, err
	}
	journal.Tag = tag

	rcNotes := ""
	if !opts.DryRun {
		latest := ""
		if repo, err := detect.Repo(opts.Dir); err == nil && len(repo.Tags) > 0 {
			latest = LatestTag(repo.Tags)
		}
		if opts.NotesFile != "" {
			b, err := os.ReadFile(opts.NotesFile)
			if err != nil {
				return res, err
			}
			rcNotes = string(b)
		} else if n, err := notes.Generate(opts.Dir, latest, "HEAD"); err == nil {
			rcNotes = n
		}
	}

	rc := &pipeline.Context{
		Project: p, Global: g, Tag: tag, Version: version, Targets: targets, Formats: opts.Formats,
		Provider: prov, DryRun: opts.DryRun, Draft: opts.Draft, Prerelease: prerelease, NoCommit: opts.NoCommit,
		Retag: opts.Retag, UpdateNotes: opts.NotesFile != "", Notes: rcNotes, PublishOnly: opts.PublishOnly,
		WorkDir: filepath.Join(config.StateDir(), p.Name, tag), Journal: journal, Log: opts.Log,
	}
	if opts.Resume || opts.PublishOnly {
		rc.Assets = append(rc.Assets, journal.Assets...)
	}
	steps := pipeline.DefaultSteps()
	if opts.PublishOnly {
		steps = pipeline.SelectSteps(steps, []string{"publish"})
	}
	if !opts.DryRun && opts.Confirm != nil {
		if !opts.Confirm(fmt.Sprintf("release %s %s? [y/N] ", p.Name, tag)) {
			return res, fmt.Errorf("aborted")
		}
	}
	runner := &pipeline.Runner{Steps: steps, Journal: journal, Resume: opts.Resume}
	if err := runner.Run(ctx, rc); err != nil {
		return res, err
	}
	if !opts.DryRun {
		hpath := filepath.Join(config.StateDir(), "history.jsonl")
		if err := history.Append(hpath, history.Entry{Project: p.Name, Tag: tag, At: time.Now().Format(time.RFC3339)}); err != nil {
			logf(opts.Log, "warning: history: %v\n", err)
		}
	}
	return res, nil
}

// resolveReleaseTag chooses the tag for a run: explicit tag, publish-only
// journal tag, the latest existing tag for a retag without an explicit tag,
// or the next semver from the bump and prerelease channel.
func resolveReleaseTag(p config.Project, opts Options) (string, error) {
	if opts.Tag != "" {
		return opts.Tag, nil
	}
	if opts.PublishOnly {
		return LatestJournalTag(p.Name)
	}
	latest := "-"
	if repo, err := detect.Repo(opts.Dir); err == nil {
		latest = LatestTag(repo.Tags)
	}
	if opts.Retag {
		if latest == "-" || latest == "" {
			return "", fmt.Errorf("no existing tag to retag")
		}
		return latest, nil
	}
	pre := p.Prerelease
	if opts.Stable {
		pre = ""
	} else if opts.Pre != "" {
		pre = opts.Pre
	}
	return NextTagPre(latest, opts.Bump, pre)
}

// LatestJournalTag finds the most recent release journal for a project.
func LatestJournalTag(project string) (string, error) {
	tag, _ := pipeline.LatestJournal(project)
	if tag == "" {
		return "", fmt.Errorf("no release journal for %s; pass --tag", project)
	}
	return tag, nil
}

// LatestTag returns the highest valid semver tag, or "-".
func LatestTag(tags []string) string {
	best := ""
	for _, t := range tags {
		if semver.IsValid(t) && (best == "" || semver.Compare(t, best) > 0) {
			best = t
		}
	}
	if best == "" {
		return "-"
	}
	return best
}

// NextTag returns the tag after applying bump to the latest tag.
func NextTag(latest, bump string) (string, error) {
	return NextTagPre(latest, bump, "")
}

func bumpCore(latest, bump string) (string, error) {
	base := strings.TrimPrefix(latest, "v")
	if i := strings.IndexAny(base, "-+"); i >= 0 {
		base = base[:i]
	}
	parts := strings.Split(base, ".")
	nums := make([]int, 3)
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return "", fmt.Errorf("latest tag %q is not semver", latest)
		}
		nums[i] = n
	}
	switch bump {
	case "", "patch":
		nums[2]++
	case "minor":
		nums[1]++
		nums[2] = 0
	case "major":
		nums[0]++
		nums[1], nums[2] = 0, 0
	default:
		return "", fmt.Errorf("unknown bump %q", bump)
	}
	return fmt.Sprintf("v%d.%d.%d", nums[0], nums[1], nums[2]), nil
}

// NextTagPre applies bump to latest. With a pre identifier it keeps a running
// prerelease series (v0.1.2-beta -> v0.1.2-beta.1 -> v0.1.2-beta.2) or starts
// a new one (v0.1.2 -> v0.1.3-beta). With no pre identifier it graduates a
// prerelease to its final tag (v0.1.2-beta.2 -> v0.1.2).
func NextTagPre(latest, bump, pre string) (string, error) {
	if latest == "" || latest == "-" {
		if pre != "" {
			return "v0.1.0-" + pre, nil
		}
		return "v0.1.0", nil
	}
	if !semver.IsValid(latest) {
		return "", fmt.Errorf("latest tag %q is not semver", latest)
	}
	latestPre := strings.TrimPrefix(semver.Prerelease(latest), "-")
	if pre == "" {
		if latestPre != "" && (bump == "" || bump == "patch") {
			core := stripPreBuild(latest, latestPre)
			return core, nil
		}
		return bumpCore(latest, bump)
	}
	if (bump == "" || bump == "patch") && (latestPre == pre || strings.HasPrefix(latestPre, pre+".")) {
		next := pre + ".1"
		if latestPre != pre {
			n, err := strconv.Atoi(strings.TrimPrefix(latestPre, pre+"."))
			if err != nil {
				return "", fmt.Errorf("latest tag %q has a non-numeric prerelease suffix", latest)
			}
			next = fmt.Sprintf("%s.%d", pre, n+1)
		}
		core := stripPreBuild(latest, latestPre)
		return core + "-" + next, nil
	}
	bumped, err := bumpCore(latest, bump)
	if err != nil {
		return "", err
	}
	return bumped + "-" + pre, nil
}

func stripPreBuild(tag, pre string) string {
	t := tag
	if i := strings.Index(t, "+"); i >= 0 {
		t = t[:i]
	}
	return strings.TrimSuffix(t, "-"+pre)
}

// ResolveTargets picks flag > project > global > adapter defaults.
func ResolveTargets(projectTargets, globalTargets []string, flagTargets string, ad adapter.Adapter) ([]adapter.Target, error) {
	names := projectTargets
	if len(names) == 0 {
		names = globalTargets
	}
	if flagTargets != "" {
		names = strings.Split(flagTargets, ",")
	}
	if len(names) == 0 && ad != nil {
		for _, t := range ad.DefaultTargets() {
			names = append(names, t.String())
		}
	}
	seen := map[string]bool{}
	var out []adapter.Target
	for _, s := range names {
		tg, err := adapter.ParseTarget(strings.TrimSpace(s))
		if err != nil {
			return nil, err
		}
		if !seen[tg.String()] {
			seen[tg.String()] = true
			out = append(out, tg)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no targets configured")
	}
	return out, nil
}
