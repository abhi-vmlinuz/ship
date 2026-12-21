package cli

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/abhi-vmlinuz/ship/internal/mcp"
)

func runMCP(args []string, stdout, stderr io.Writer) int {
	fsx := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	if fsx.NArg() > 0 {
		fmt.Fprintln(stderr, "ship: mcp takes no arguments")
		return 2
	}
	mcp.Version = Version
	if err := mcp.Serve(os.Stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "ship: mcp: %v\n", err)
		return 1
	}
	return 0
}
