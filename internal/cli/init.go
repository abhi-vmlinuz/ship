package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/abhi-vmlinuz/ship/internal/pkgbuild"
	"github.com/abhi-vmlinuz/ship/internal/project"
)

// promptFormats asks which optional package formats to build. tar.gz is
// always included; unsupported names are dropped.
func promptFormats(r io.Reader, w io.Writer) []string {
	fmt.Fprint(w, "package formats beyond tar.gz (deb,rpm,xbps; empty for none): ")
	line, _ := bufio.NewReader(r).ReadString('\n')
	var out []string
	for _, f := range splitComma(line) {
		if pkgbuild.Supported(f) {
			out = append(out, f)
		}
	}
	return out
}

func runInit(args []string, stdout, stderr io.Writer) int {
	fsx := flag.NewFlagSet("init", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	lang := fsx.String("lang", "", "force an adapter")
	formatsFlag := fsx.String("formats", "", "comma-separated package formats (deb,rpm,xbps)")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	formats := splitComma(*formatsFlag)
	if len(formats) == 0 && stdinIsTerminal() {
		formats = promptFormats(os.Stdin, stderr)
	}
	_, checks, err := project.Init(project.InitOptions{Dir: dir, Lang: *lang, Formats: formats})
	if err != nil {
		fmt.Fprintf(stderr, "ship: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s\n", filepath.Join(dir, "ship.toml"))
	for _, w := range checks {
		fmt.Fprintf(stdout, "[check] %s\n", w)
	}
	fmt.Fprintln(stdout, "next: ship add .")
	return 0
}
