package cli

import (
	"flag"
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

func runRelease(args []string, stdout, stderr io.Writer) int {
	fsx := flag.NewFlagSet("release", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	bump := fsx.String("bump", "patch", "patch|minor|major")
	tagFlag := fsx.String("tag", "", "explicit tag")
	targetsFlag := fsx.String("targets", "", "comma-separated os/arch targets")
	draft := fsx.Bool("draft", false, "create a draft release")
	dryRun := fsx.Bool("dry-run", false, "print commands only")
	_ = fsx.Bool("yes", false, "no prompts")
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

	targetNames := p.Build.Targets
	if len(targetNames) == 0 {
		targetNames = g.Build.Targets
	}
	if *targetsFlag != "" {
		targetNames = strings.Split(*targetsFlag, ",")
	}
	var targets []adapter.Target
	for _, s := range targetNames {
		tg, err := adapter.ParseTarget(strings.TrimSpace(s))
		if err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
		targets = append(targets, tg)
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
		WorkDir: filepath.Dir(jpath), Journal: journal, Log: stderr,
	}
	steps := pipeline.DefaultSteps()
	if *publishOnly {
		steps = pipeline.SelectSteps(steps, []string{"publish"})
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
	fmt.Fprintf(stdout, "released %s %s\n", p.Name, tag)
	return 0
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

var _ = os.Getenv
