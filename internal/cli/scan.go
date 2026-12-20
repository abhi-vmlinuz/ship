package cli

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
)

func runScan(args []string, stdout, stderr io.Writer) int {
	args = flagsFirst(args)
	fsx := flag.NewFlagSet("scan", flag.ContinueOnError)
	fsx.SetOutput(stderr)
	add := fsx.Bool("add", false, "register every discovered repo")
	if err := fsx.Parse(args); err != nil {
		return 2
	}
	root := "."
	if fsx.NArg() > 0 {
		root = fsx.Arg(0)
	}
	var found []string
	filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() && e.Name() == ".git" {
			found = append(found, filepath.Dir(path))
			return filepath.SkipDir
		}
		return nil
	})
	for _, repo := range found {
		if !*add {
			fmt.Fprintln(stdout, repo)
			continue
		}
		abs, _ := filepath.Abs(repo)
		if _, _, err := addProject(abs, "", ""); err != nil {
			fmt.Fprintf(stderr, "ship: %s: %v\n", repo, err)
			continue
		}
		if err := registerPath(abs); err != nil {
			fmt.Fprintf(stderr, "ship: %s: %v\n", repo, err)
			continue
		}
		fmt.Fprintf(stdout, "added %s\n", repo)
	}
	return 0
}

// flagsFirst moves flags before positionals so `scan <dir> --add` works.
func flagsFirst(args []string) []string {
	var flags, rest []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
		} else {
			rest = append(rest, a)
		}
	}
	return append(flags, rest...)
}
