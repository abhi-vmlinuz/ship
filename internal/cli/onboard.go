package cli

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/abhi-vmlinuz/ship/internal/onboard"
	"github.com/abhi-vmlinuz/ship/internal/ui"
)

func runOnboard(args []string, stdout, stderr io.Writer) int {
	fsx := flag.NewFlagSet("onboard", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	asJSON := fsx.Bool("json", false, "json output")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	if fsx.NArg() > 0 {
		fmt.Fprintln(stderr, "ship: onboard takes no arguments")
		return 2
	}
	res, err := onboard.Run(context.Background())
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	if *asJSON {
		if err := ui.JSON(stdout, res); err != nil {
			return 1
		}
		return 0
	}
	fmt.Fprintln(stdout, res.Message)
	return 0
}
