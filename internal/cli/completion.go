package cli

import (
	"fmt"
	"io"

	"github.com/abhi-vmlinuz/ship/completions"
)

func runCompletion(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: ship completion [bash|zsh|fish]")
		return 2
	}
	switch args[0] {
	case "bash":
		fmt.Fprint(stdout, completions.Bash)
	case "zsh":
		fmt.Fprint(stdout, completions.Zsh)
	case "fish":
		fmt.Fprint(stdout, completions.Fish)
	default:
		fmt.Fprintf(stderr, "ship: unsupported shell %q (bash, zsh, fish)\n", args[0])
		return 2
	}
	return 0
}
