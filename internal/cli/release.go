package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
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

func runRelease(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args, "--tag", "--bump", "--targets", "--notes-file")
	fsx := flag.NewFlagSet("release", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	bump := fsx.String("bump", "patch", "patch|minor|major")
	tagFlag := fsx.String("tag", "", "explicit tag")
	targetsFlag := fsx.String("targets", "", "comma-separated os/arch targets")
	draft := fsx.Bool("draft", false, "create a draft release")
	dryRun := fsx.Bool("dry-run", false, "print commands only")
	yes := fsx.Bool("yes", false, "no prompts")
	notesFile := fsx.String("notes-file", "", "release notes file")
	resume := fsx.Bool("resume", false, "resume from the journal")
	publishOnly := fsx.Bool("publish-only", false, "only upload the release")
	noCommit := fsx.Bool("no-commit", false, "do not commit the version bump")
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
	if *publishOnly && tag == "" {
		t, err := latestJournalTag(p.Name)
		if err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
		tag = t
	}
	if tag == "" {
		latest := "-"
		if repo, err := detect.Repo(dir); err == nil {
			latest = latestTag(repo.Tags)
		}
		tag, err = nextTag(latest, *bump)
		if err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
	}
	version := strings.TrimPrefix(tag, "v")

	ad, _ := adapter.Get(p.Build.Adapter)
	targets, err := resolveTargets(p.Build.Targets, g.Build.Targets, *targetsFlag, ad)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}

	rcNotes := ""
	var prov provider.Provider
	if p.Forge != "" {
		prov, err = provider.New(p.Forge)
		if err != nil && !*dryRun {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
	}

	jpath := pipeline.JournalPath(p.Name, tag)
	journal, err := pipeline.LoadJournal(jpath)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	journal.Tag = tag

	if !*dryRun {
		latest := ""
		if repo, err := detect.Repo(dir); err == nil && len(repo.Tags) > 0 {
			latest = latestTag(repo.Tags)
		}
		if *notesFile != "" {
			b, err := os.ReadFile(*notesFile)
			if err != nil {
				fmt.Fprintf(stderr, "ship: %v\n", err)
				return 1
			}
			rcNotes = string(b)
		} else if n, err := notes.Generate(dir, latest, "HEAD"); err == nil {
			rcNotes = n
		}
	}

	rc := &pipeline.Context{
		Project: p, Global: g, Tag: tag, Version: version, Targets: targets,
		Provider: prov, DryRun: *dryRun, Draft: *draft, NoCommit: *noCommit, Notes: rcNotes, PublishOnly: *publishOnly,
		WorkDir: filepath.Join(config.StateDir(), p.Name, tag), Journal: journal, Log: stderr,
	}
	if *resume || *publishOnly {
		rc.Assets = append(rc.Assets, journal.Assets...)
	}
	steps := pipeline.DefaultSteps()
	if *publishOnly {
		steps = pipeline.SelectSteps(steps, []string{"publish"})
	}
	if !*dryRun && !*yes && stdinIsTerminal() {
		if !confirm(os.Stdin, stderr, fmt.Sprintf("release %s %s? [y/N] ", p.Name, tag)) {
			fmt.Fprintln(stderr, "aborted")
			return 1
		}
	}
	runner := &pipeline.Runner{Steps: steps, Journal: journal, Resume: *resume}
	if err := runner.Run(nil, rc); err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	if !*dryRun {
		hpath := filepath.Join(config.StateDir(), "history.jsonl")
		if err := history.Append(hpath, history.Entry{Project: p.Name, Tag: tag, At: time.Now().Format(time.RFC3339)}); err != nil {
			fmt.Fprintf(stderr, "ship: warning: history: %v\n", err)
		}
	}
	if *dryRun {
		fmt.Fprintf(stdout, "dry run: %s %s (nothing changed)\n", p.Name, tag)
		return 0
	}
	fmt.Fprintf(stdout, "released %s %s\n", p.Name, tag)
	return 0
}

// latestJournalTag finds the most recent release journal for a project.
func latestJournalTag(project string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(config.StateDir(), project, "v*.json"))
	if len(matches) == 0 {
		return "", fmt.Errorf("no release journal for %s; pass --tag", project)
	}
	sort.Slice(matches, func(i, j int) bool {
		fi, _ := os.Stat(matches[i])
		fj, _ := os.Stat(matches[j])
		return fi.ModTime().After(fj.ModTime())
	})
	return strings.TrimSuffix(filepath.Base(matches[0]), ".json"), nil
}

// nextTag returns the tag after applying bump to the latest tag.
func nextTag(latest, bump string) (string, error) {
	if latest == "" || latest == "-" {
		return "v0.1.0", nil
	}
	if !semver.IsValid(latest) {
		return "", fmt.Errorf("latest tag %q is not semver", latest)
	}
	parts := strings.Split(strings.TrimPrefix(latest, "v"), ".")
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

func confirm(r io.Reader, w io.Writer, prompt string) bool {
	fmt.Fprint(w, prompt)
	var line string
	if _, err := fmt.Fscanln(r, &line); err != nil {
		return false
	}
	switch strings.ToLower(line) {
	case "y", "yes":
		return true
	}
	return false
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	nullInfo, err := os.Stat(os.DevNull)
	if err != nil {
		return true
	}
	return !os.SameFile(info, nullInfo)
}

// resolveTargets picks flag > project > global > adapter defaults.
func resolveTargets(projectTargets, globalTargets []string, flagTargets string, ad adapter.Adapter) ([]adapter.Target, error) {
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
