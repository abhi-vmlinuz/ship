<p align="center">
  <img src="assets/ship-logo.svg" alt="ship logo" width="140">
</p>

<h1 align="center">ship</h1>

<p align="center">Signed releases for your own projects, from your own machine.</p>

`ship` turns a git repo into a signed GitHub or GitLab release: it detects the project,
bumps versions, cross-builds the target matrix, packages tarballs, writes
checksums, signs them with minisign, tags, pushes and publishes. Every step is
journaled, so a failed release resumes where it stopped instead of starting over.

Built for a fleet of small CLI tools in Go and Rust. GitHub Actions is optional;
the machine you build on is enough. GitHub (via `gh`) and GitLab (via `glab`)
are first-class providers, plus a local directory provider for testing.

![ship dashboard](assets/screenshots/dashboard.png)

## Status

Early. One engine with three faces: the CLI, the TUI (`ship tui`) and an MCP
server (`ship mcp`).

## Build

```sh
go build -o ship .
# or
go install github.com/abhi-vmlinuz/ship@latest
```

For the man page and shell completions:

```sh
make install   # installs into ~/.local by default
man ship
source <(ship completion bash)   # or zsh / fish
```

## Usage

```sh
ship                             # open the interactive TUI
ship onboard                    # create the one-time signing key + global config
ship add ~/projects/tquery     # detect + register a repo
ship scan ~/projects --add     # discover and register everything
ship ls                        # fleet overview
ship status tquery             # one project in detail
ship version tquery            # show version sources
ship version tquery set 0.2.0  # bump them
ship release tquery --bump minor
ship release tquery --tag v0.2.0 --retag   # rebuild an existing release
ship update --check            # is a newer ship out?
ship doctor                    # toolchains, keys, auth
```

## Documentation

- [CLI reference](docs/CLI.md)
- Shared update policy for all projects: `~/projects/UPDATE-POLICY.md`

- Design: [docs/superpowers/specs/2026-12-20-ship-release-engine-design.md](docs/superpowers/specs/2026-12-20-ship-release-engine-design.md)
- Plan: [docs/superpowers/plans/2026-12-20-ship-release-engine.md](docs/superpowers/plans/2026-12-20-ship-release-engine.md)