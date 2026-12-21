package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/abhi-vmlinuz/ship/internal/brand"
)

func runLogo(args []string, stdout, stderr io.Writer) int {
	if os.Getenv("NO_COLOR") != "" {
		fmt.Fprint(stdout, brand.LogoPlain())
		return 0
	}
	fmt.Fprint(stdout, brand.Logo())
	return 0
}
