package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/abhi-vmlinuz/ship/internal/release"
)

func runAttach(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args, "--tag", "--formats", "--notes-file")
	fsx := flag.NewFlagSet("attach", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	tagFlag := fsx.String("tag", "", "release tag (default: latest journal tag)")
	formatsFlag := fsx.String("formats", "", "comma-separated package formats (deb,rpm,xbps)")
	notesFile := fsx.String("notes-file", "", "release notes file to edit the existing release description")
	dryRun := fsx.Bool("dry-run", false, "print what would happen")
	yes := fsx.Bool("yes", false, "no prompts")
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
	opts := release.AttachOptions{Dir: dir, Tag: *tagFlag, Formats: splitComma(*formatsFlag), NotesFile: *notesFile, DryRun: *dryRun, Log: stderr}
	if !*yes && !*dryRun && stdinIsTerminal() {
		opts.Confirm = func(prompt string) bool { return confirm(os.Stdin, stderr, prompt) }
	}
	tag, err := release.Attach(context.Background(), opts)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	if *dryRun {
		fmt.Fprintf(stdout, "dry run: attach to %s (nothing changed)\n", tag)
		return 0
	}
	fmt.Fprintf(stdout, "attached to %s\n", tag)
	return 0
}
