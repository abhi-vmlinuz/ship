package cli

import (
	"io"

	"github.com/abhi-vmlinuz/ship/internal/tui"
)

func runTui(args []string, stdout, stderr io.Writer) int {
	return tui.Run(tui.Options{Version: Version, Out: stdout})
}
