package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/abhi-vmlinuz/ship/internal/doctor"
	"github.com/abhi-vmlinuz/ship/internal/ui"
)

func runDoctor(args []string, stdout, stderr io.Writer) int {
	fsx := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	asJSON := fsx.Bool("json", false, "json output")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	checks := doctor.Checks()
	if *asJSON {
		if err := ui.JSON(stdout, checks); err != nil {
			return 1
		}
	} else {
		for _, c := range checks {
			fmt.Fprintf(stdout, "%-7s %-30s %s\n", c.Status, c.Check, c.Detail)
		}
	}
	return doctor.ExitCode(checks)
}
