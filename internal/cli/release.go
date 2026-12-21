package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/release"
)

func runRelease(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args, "--tag", "--bump", "--targets", "--formats", "--notes-file", "--pre")
	fsx := flag.NewFlagSet("release", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	bump := fsx.String("bump", "patch", "patch|minor|major")
	tagFlag := fsx.String("tag", "", "explicit tag")
	targetsFlag := fsx.String("targets", "", "comma-separated os/arch targets")
	formatsFlag := fsx.String("formats", "", "comma-separated package formats (deb,rpm,xbps)")
	preFlag := fsx.String("pre", "", "prerelease identifier, e.g. beta (overrides ship.toml)")
	stableFlag := fsx.Bool("stable", false, "cut a final release even if ship.toml sets prerelease")
	draft := fsx.Bool("draft", false, "create a draft release")
	retag := fsx.Bool("retag", false, "move an existing tag to HEAD, force-push it and overwrite existing assets")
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
	opts := release.Options{
		Dir: dir, Tag: *tagFlag, Bump: *bump, Targets: *targetsFlag, Formats: splitComma(*formatsFlag),
		Pre: *preFlag, Stable: *stableFlag, Draft: *draft, Retag: *retag,
		DryRun: *dryRun, NotesFile: *notesFile, Resume: *resume, PublishOnly: *publishOnly,
		NoCommit: *noCommit, Log: stderr,
	}
	if !*yes && !*dryRun && stdinIsTerminal() {
		opts.Confirm = func(prompt string) bool { return confirm(os.Stdin, stderr, prompt) }
	}
	res, err := release.Run(context.Background(), opts)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	if res.DryRun {
		fmt.Fprintf(stdout, "dry run: %s %s (nothing changed)\n", res.Project, res.Tag)
		return 0
	}
	fmt.Fprintf(stdout, "released %s %s\n", res.Project, res.Tag)
	return 0
}

// splitComma splits a comma list, trimming blanks and dropping empties.
func splitComma(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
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
