package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/ui"
	upd "github.com/abhi-vmlinuz/ship/internal/update"
)

func runUpdate(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args, "--channel")
	fsx := flag.NewFlagSet("update", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	checkOnly := fsx.Bool("check", false, "check for a newer release without installing")
	yes := fsx.Bool("yes", false, "install without a confirmation prompt")
	channel := fsx.String("channel", "", "release channel: stable or beta")
	rollback := fsx.Bool("rollback", false, "restore the binary saved by the last update")
	asJSON := fsx.Bool("json", false, "json output for --check")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	if fsx.NArg() > 0 {
		fmt.Fprintln(stderr, "ship: update takes no project argument")
		return 2
	}
	g, err := config.LoadGlobal()
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	client := upd.ShipClient(g, Version)
	if *channel != "" {
		ch, err := upd.NormalizeChannel(*channel)
		if err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 2
		}
		client.Channel = ch
	}
	ctx := context.Background()
	if *rollback {
		res, err := client.Rollback(ctx)
		if err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, res.Message)
		return 0
	}
	if *checkOnly {
		res, err := client.RunCheck(ctx)
		if *asJSON {
			if jerr := ui.JSON(stdout, res); jerr != nil {
				return 1
			}
		} else {
			fmt.Fprintln(stdout, upd.Summary(res))
		}
		if err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
		return 0
	}
	if !*yes {
		if !stdinIsTerminal() {
			fmt.Fprintln(stderr, "ship: refusing an unattended update; pass --yes to install without a prompt")
			return 2
		}
		rel, err := client.Check(ctx)
		if err != nil {
			fmt.Fprintf(stderr, "ship: %v\n", err)
			return 1
		}
		if !rel.Available {
			fmt.Fprintln(stdout, upd.Summary(rel))
			return 0
		}
		if !confirm(os.Stdin, stderr, fmt.Sprintf("update ship %s -> %s? [y/N] ", rel.Current, rel.Latest)) {
			fmt.Fprintln(stderr, "ship: aborted")
			return 1
		}
	}
	res, err := client.Install(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, res.Message)
	return 0
}
