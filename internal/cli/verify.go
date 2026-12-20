package cli

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/abhi-vmlinuz/ship/internal/release"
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
	summary, err := release.Verify(context.Background(), release.VerifyOptions{Dir: dir, Tag: *tagFlag, Log: stderr})
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, summary)
	return 0
}
