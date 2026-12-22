package cli

import (
	"fmt"
	"io"
)

// Version is set at build time via -ldflags.
var Version = "0.1.6"

const usage = `ship - signed release engine

usage: ship [command] [flags]

run without a command to open the interactive TUI.

commands:
  onboard  create the signing key and global config (one-time)
  add      register a repository
  scan     discover repositories
  ls       list registered projects
  status   show project detail
  doctor   check the environment
  version  show or set the project version
  release  build, sign and publish a release
  attach   add package formats to an existing release
  verify   verify a published release
  update   check for or install a newer ship
  log      release history
  init     wire the release convention into a repo
  mcp      run the MCP server on stdio
  completion  print shell completion (bash, zsh, fish)
  tui         interactive dashboard
`

func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return runTui(nil, stdout, stderr)
	}
	switch args[0] {
	case "--version":
		fmt.Fprintf(stdout, "ship %s\n", Version)
		return 0
	case "--help", "-h", "help":
		fmt.Fprint(stdout, usage)
		return 0
	case "onboard", "setup":
		return runOnboard(args[1:], stdout, stderr)
	case "add":
		return runAdd(args[1:], stdout, stderr)
	case "scan":
		return runScan(args[1:], stdout, stderr)
	case "ls":
		return runLs(args[1:], stdout, stderr)
	case "status":
		return runStatus(args[1:], stdout, stderr)
	case "version":
		return runVersion(args[1:], stdout, stderr)
	case "release":
		return runRelease(args[1:], stdout, stderr)
	case "attach":
		return runAttach(args[1:], stdout, stderr)
	case "verify":
		return runVerify(args[1:], stdout, stderr)
	case "update":
		return runUpdate(args[1:], stdout, stderr)
	case "log":
		return runLog(args[1:], stdout, stderr)
	case "doctor":
		return runDoctor(args[1:], stdout, stderr)
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "mcp":
		return runMCP(args[1:], stdout, stderr)
	case "completion":
		return runCompletion(args[1:], stdout, stderr)
	case "tui":
		return runTui(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "ship: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
