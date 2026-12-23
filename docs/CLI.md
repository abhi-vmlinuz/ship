# ship CLI reference

Developer-side release engine: detect a repo, build, sign and publish releases.
Installed tools update themselves; `ship` never installs or updates them.

Forge providers are selected by the project's `forge` field: `github` uses
`gh`, `gitlab` uses `glab`, and `local` writes assets under `SHIP_LOCAL_DIR`
(or `dist/`) for testing. GitLab group/subgroup namespaces are supported.

## Conventions

- Flags can appear before or after the project argument: `ship release ./repo --dry-run` works.
- `[project]` is a registered project name, a path, or omitted for the current directory.
- Every command accepts `--json` where noted; logs go to stderr, data to stdout.
- Exit codes: `0` success, `1` failure, `2` usage error.

## Quick start

```sh
ship onboard                        # one-time signing key + global config
ship add ~/projects/tquery        # detect and register
ship status tquery                # what was detected
ship release tquery --dry-run     # the plan, nothing changed
ship release tquery --bump patch  # for real
ship verify tquery                # re-download and check signature + checksums
```

## Commands

### ship onboard

```
ship onboard [--json]
```

One-time machine onboarding. On a fresh machine with `minisign` on `PATH` it
creates a passwordless Ed25519 minisign key pair at
`~/.config/ship/minisign.key` and `~/.config/ship/minisign.pub`, then writes
`~/.config/ship/config.toml` with the signing key path, public key and default
build/update settings. `ship setup` is an alias.

The operation is idempotent and shared by every surface. Once onboarding has
completed, running it again from the CLI, TUI or MCP returns
`already onboarded` and changes nothing. If the TUI onboarded first, the CLI is
a no-op; if the CLI onboarded first, the TUI opens straight to the dashboard.
A lock and re-check prevent concurrent attempts from creating two keys. It
never overwrites an existing key file or partially configured `[sign]` values.

```sh
ship onboard
ship onboard --json
```

### ship add

```
ship add [path] [--name NAME] [--forge FORGE]
```

Detects the repo (remote, language, binaries, version sources, payload) and
writes `ship.toml` when absent. An existing `ship.toml` is merged: only empty
fields are filled, never overwritten.

```sh
ship add
ship add ~/projects/ports
ship add . --name ports --forge github
```

### ship scan

```
ship scan [dir] [--add]
```

Finds every `.git` repository under a directory. Prints them by default;
`--add` registers each one (same detection as `add`).

```sh
ship scan ~/projects
ship scan ~/projects --add
```

### ship ls

```
ship ls [--json]
```

Fleet overview: name, forge, latest semver tag, whether the tree is dirty.

```sh
ship ls
ship ls --json | tq
```

### ship status

```
ship status [project] [--json]
```

One project in detail: path, branch and HEAD, latest tag, whether a release
exists, adapter and targets, and every version source with its current value.

```sh
ship status
ship status tquery --json
```

### ship version

```
ship version [project] [show | set X.Y.Z] [--json]
```

Reads or rewrites every version source. `set` requires each pattern to match
exactly once; zero or several matches abort without touching the file.

```sh
ship version tquery
ship version tquery set 0.2.0
ship version --json
```

### ship release

```
ship release [project] [flags]
```

| Flag | Meaning |
| --- | --- |
| `--bump patch\|minor\|major` | Next tag from the latest tag (default `patch`) |
| `--tag vX.Y.Z` | Explicit tag instead of a bump |
| `--targets linux/amd64,linux/arm64` | Override the target matrix |
| `--formats deb,rpm` | Package formats beside the tarball (`deb`, `rpm`, `xbps`) |
| `--pre beta` | Prerelease identifier for the next tag; repeated runs auto-increment (`-beta`, `-beta.1`, ...) and mark the forge release prerelease |
| `--stable` | Cut a final tag even when `ship.toml` sets `prerelease = "beta"` |
| `--draft` | Create a draft release instead of publishing |
| `--retag` | Move an existing tag to HEAD, force-push it, and overwrite the existing release assets |
| `--dry-run` | Print every step, change nothing, write no journal |
| `--yes` | Skip the confirmation prompt |
| `--notes-file FILE` | Use release notes from a file |
| `--resume` | Continue a failed release from its journal |
| `--publish-only` | Upload only (release already tagged) |
| `--no-commit` | Do not commit the version bump |

The pipeline: preflight, bump, build, package, sign, tag+push, publish. Build and
sign finish before the tag is pushed, so a failed build leaves no tag behind.

Provider note: GitHub releases support draft and prerelease flags. GitLab
releases have no equivalent flags in the `glab` flow used by ship, so `--draft`
and the prerelease marker are no-ops for GitLab projects; the tag itself still
carries any prerelease suffix.

```sh
ship release --dry-run
ship release tquery
ship release tquery --bump minor
ship release tquery --tag v0.2.0 --draft
ship release tquery --targets linux/amd64
ship release tquery --notes-file CHANGELOG.md
ship release tquery --tag v0.2.0 --retag   # rebuild an existing tag in place
```

Steps with nothing to do are marked skipped rather than ok: for example,
`bump` is skipped when every configured version file already matches the target
version, as happens when retagging the current release without a version bump.

`--retag` is destructive: it moves the tag to HEAD, force-pushes it, and
overwrites existing release assets with the same names. Build and sign still
finish before the tag moves, so a failed rebuild leaves the old tag untouched.
When `--retag` is passed without `--tag`, the latest existing tag is used (in
the TUI, toggling Retag prefills the Tag field with that tag and the empty Tag
field shows the auto-derived next tag). Use it to replace a broken release; use
`--publish-only` when only the upload failed.

`--retag --notes-file FILE` also replaces the existing release description with
the file contents during publish (`PublishStep` calls the provider's
`EditRelease`). Without `--notes-file`, the existing description is left
untouched even though assets are overwritten. The same notes-only update is
available without rebuilding through `ship attach --tag TAG --notes-file FILE`.

Native package versions are derived from the release version: semver
prereleases such as `0.1.3-beta.1` become `0.1.3~beta.1` in deb, rpm and xbps
so they sort before the final `0.1.3` and RPM never sees an illegal `-` in its
`Version` field. Build metadata (`+...`) is dropped from package versions.
Tarball and asset names still use the release version unchanged.

Rust cross targets such as `linux/arm64` need both the rustup target and a
cross linker. Preflight checks for both before bumping or building. When
`aarch64-linux-gnu-gcc` is on `PATH`, ship passes the cargo linker and `CC_*`
environment variables automatically; otherwise install `gcc-aarch64-linux-gnu`
or set `CARGO_TARGET_AARCH64_UNKNOWN_LINUX_GNU_LINKER` and use the current
host target if you do not need arm64.

Recovering a failed release:

```sh
ship release tquery --resume          # continue at the first failed step
ship release tquery --publish-only    # assets are built and signed, upload only
ship log tquery                      # what happened last time
```

### ship attach

```
ship attach [project] [--tag TAG] [--formats LIST] [--notes-file FILE] [--dry-run] [--yes]
```

Adds package formats to a release that already exists, without a new tag.
The binaries come from the published tarballs, so nothing is rebuilt from
source. The existing assets are downloaded, the new packages are built, then
`checksums.txt` is regenerated over every asset (old and new) and
re-signed before the upload. Requested formats default to the project's
`[package].formats`; the tag defaults to the latest release journal.

`--notes-file FILE` optionally replaces the existing release description after
the new assets are uploaded (or edits it alone when no new package format is
requested). Without the flag the release notes are left untouched. A missing
notes file fails before downloading or building anything.

Multi-component and flat releases are supported: attach maps the published
tarballs or flat assets back to each binary/target and builds one native
package per binary using the same package names, per-binary man/completions,
and configured `[package].files`, scripts and group/user accounts as
`ship release`. If the release has no published binaries/assets, attach fails
with a clear error even in dry-run (use `ship release --retag` to rebuild from
source).

```sh
ship attach tquery --formats deb,rpm
ship attach tquery --tag v0.1.4 --formats xbps --notes-file RELEASE_NOTES.md
ship attach tquery --tag v0.1.4 --notes-file RELEASE_NOTES.md   # notes-only edit
ship attach --tag v0.1.4 --formats xbps --dry-run
```

### ship verify

```
ship verify [project] [--tag TAG]
```

Downloads the release assets, verifies `checksums.txt.minisig` with the
configured public key using the in-process native minisign verifier (the
external `minisign` binary is not required, matching `ship update`), then
checks every sha256 in `checksums.txt`. Every checksum line must be a valid
64-character sha256 and a safe asset basename (no `/`, `\`, `..` or duplicate
entries). Verification also fails if any downloaded asset other than
`checksums.txt` or `checksums.txt.minisig` is missing from `checksums.txt`.

```sh
ship verify tquery
ship verify tquery --tag v0.1.4
```

### ship update

```
ship update [--check] [--yes] [--channel stable|beta] [--rollback] [--json]
```

Checks for a newer ship release and optionally installs it. `--check` only
reports the result and refreshes the cache. `--rollback` restores the binary
saved by the last update.

GitHub API requests are authenticated when possible. Ship checks
`GITHUB_TOKEN`, then `GH_TOKEN`, then `gh auth token`, so it can use your
existing `gh` login and the authenticated API rate limit instead of the
anonymous 60 requests/hour limit. Tokens are only kept in memory and are never
written to the cache or logs. If the API still returns a rate-limit response,
the error includes the reset time and suggests setting `GITHUB_TOKEN`/`GH_TOKEN`
or running `gh auth login`.

Installation verifies the minisign signature over `checksums.txt` with the
public key pinned in the binary, checks the archive sha256, health-checks the
staged binary and atomically replaces the current one. Package-managed
installs (dpkg, rpm, xbps, pacman) are refused with the matching upgrade command.
Automatic checks are opt-in in Settings and never install anything.

```sh
ship update --check
ship update
ship update --yes --channel beta
ship update --rollback
```

### ship log

```
ship log [-n N] [--json]
```

Recent successful releases from `~/.local/state/ship/history.jsonl`.

```sh
ship log
ship log -n 3 --json
```

### ship doctor

```
ship doctor [--json]
```

Prints the OS first, then checks toolchains (`git` and `minisign` required;
`gh` required for GitHub projects, `glab` for GitLab projects;
`go`, `cargo`, `rpmbuild`, `dpkg-deb`, `xbps-create` reported as warnings
unless a registered project needs them - a project requesting the rpm format
makes a missing `rpmbuild` a failure), the signing key (missing keys suggest
`ship onboard`), forge
authentication, and every registered project. For Rust projects it validates
each configured target, including the rustup target and cross linker needed
for arm64. Exits `1` when something required is missing.

```sh
ship doctor
ship doctor --json
```

### ship init

```
ship init [--lang LANG] [--formats LIST]
```

Writes `ship.toml` in the current repo without registering it. Use `ship add`
afterwards (or instead). In a terminal it asks which package formats to build
beyond `tar.gz` (press Enter for none); `--formats` answers that for scripts.

```sh
ship init
ship init --lang rust
ship init --formats deb,rpm
```

### ship tui

```
ship tui
```

Running `ship` with no command opens the TUI as well. If stdin is not a
terminal it prints a hint and exits with status 1.

Interactive dashboard: every registered project, a detail pane, a live log,
and every CLI operation without retyping flags. Jobs run in the background and
the dashboard refreshes every few seconds.

| Screen | Keys |
| --- | --- |
| dashboard | `j`/`k` move, `g`/`G` first/last, `/` filter, `r` release options, `v` verify (tag picker), `s` settings, `d` doctor, `V` set version, `l` log, `x` abort a running job, `?` help, `q` quit |
| release options | `j`/`k` move, `enter` edit/toggle/choose (targets and formats open multi-select pickers), `R` start, `esc` cancel |
| verify options | `j`/`k` move, `←`/`→` change tag, `enter` choose tag, `R` verify, `esc` cancel |
| settings | `j`/`k` move, `enter` edit/toggle, `w` save, `esc` close |
| doctor | `r` re-check, `esc` back |

Pressing `v` on the dashboard (or Settings -> Release -> Verify Release) opens a
verify form whose **Tag to verify** field is a single-select dropdown of the
project's tags, defaulting to the latest tag. If no tag is known yet, it falls
back to a free-text field; an empty value verifies the latest release. Pressing
`R` runs `ship verify` for the selected tag.

The TUI labels the attach flow **Edit Release** (keeping the CLI command `ship attach`). The form takes the existing tag (single-select dropdown of repo tags),
package formats (multi-select dropdown) and an optional notes file; when notes
are supplied the existing release description is replaced after the new assets
are uploaded. In the release form, choice fields are
dropdowns, Left/Right changes toggle/choice values, and the Tag preview updates
live from bump, prerelease, stable and retag; enabling Stable clears the
prerelease id (disabling it restores the project default), and enabling Retag
targets the latest existing tag. Settings -> Update toggles automatic update
checks, picks their interval and channel, runs a check on demand, installs an
available update, rolls back the previous binary, and shows the cached result.
On startup the TUI loads the cached update result when it matches the running
version, and a newer release is shown as a full-width yellow `UPDATE AVAILABLE`
banner at the top of the dashboard and Settings screens.
In Settings, Left/Right change choice and toggle values; Left returns to the
category pane from text, readonly, multiselect and action fields. `h`/`l`/Tab
always switch panes.
The release options form covers every `ship release` flag: bump, tag,
prerelease id, stable graduation, targets, asset mode, draft, dry-run, resume,
publish-only, retag, no-commit and a notes file. Targets and package formats
open multi-select pickers whose choices are passed as `--targets` and
`--formats` for that release, so no `ship.toml` edit is needed. Settings uses
the same pickers for global defaults and project overrides, and saving
settings refreshes the dashboard. After a release, configured targets without
journal assets are shown as skipped, not queued. The dashboard also shows the
prerelease channel, flat asset layout and workspace components for the selected
project.
The dashboard tracks each pipeline step, the build target matrix, produced
artifacts, context info, the live log and the release notes preview for the
selected project - seeded from its newest journal when idle, live during a
release. On a machine without a signing key, the TUI opens a first-run
onboarding screen that creates the same key pair and config as
`ship onboard`. Once complete, the screen is not shown again and the Settings
Signing category shows onboarding as complete without a repeat action.

```sh
ship tui
```

### ship mcp

```
ship mcp
```

Runs a Model Context Protocol server on stdio (newline-delimited JSON-RPC 2.0),
for AI assistants that want to drive ship. Tools: `ship_list_projects`,
`ship_project_status`, `ship_doctor`, `ship_version`, `ship_release`,
`ship_verify`, `ship_add_project`, `ship_init_project`, `ship_release_log`,
`ship_journal`, `ship_notes`, `ship_attach`, `ship_update_status`, `ship_update`,
`ship_onboard` and `ship_config`. `ship_release` is a dry run by
default; it only releases when called with `dry_run=false` and
`confirm=true`. It accepts `pre` and `stable` to override or graduate the
project's prerelease channel, and `retag=true` to force-move an existing tag
and overwrite its assets; combining `retag=true` with `notes_file` also
replaces the existing release description. `ship_verify` accepts `tag` just
like `ship verify --tag`. `ship_project_status` reports the asset mode,
prerelease channel and workspace components. `ship_add_project` and
`ship_init_project` detect mixed-language workspaces. `ship_update` checks by
default and only installs with `confirm=true`; package-managed installs are
refused. Every tool carries MCP annotations saying whether it is read-only or
destructive. Logs never go to
stdout, which carries the protocol.

```sh
ship mcp   # speak MCP on stdin/stdout
```

### ship completion

```
ship completion [bash|zsh|fish]
```

Prints the completion script. The same files are installed by `make install`,
and deb, rpm and xbps packages install conventional `completions/<name>.{bash,fish,zsh}`
scripts and `man/<name>.1` under `/usr/share` when present in the project.

```sh
source <(ship completion bash)
ship completion fish > ~/.config/fish/completions/ship.fish
```

## Project configuration

`ship.toml` is committed with the project. Detection fills it; you override what
it got wrong.

```toml
name = "tquery"
forge = "github"
owner = "abhi-vmlinuz"
repo = "tquery"

[build]
adapter = "go"
targets = ["linux/amd64", "linux/arm64"]
bins = ["tq=."]          # name=package, or name=path for other adapters
asset = "bundle"          # or "per-bin": one archive per binary

[version]
files = [{ path = "cmd/cli.go", pattern = 'const Version = "{{version}}"', section = "" }]
ldflags = "-X main.version={{version}}"

[payload]
files = ["man/", "completions/"]   # extra files inside the archive

[package]                         # optional installable formats
formats = ["tar.gz", "deb"]        # default: ["tar.gz"]
maintainer = "Abhishek Vincent <you@example.com>"
description = "interactive JSON query engine"
license = "MIT"
homepage = "https://github.com/abhi-vmlinuz/tquery"

[update]                         # optional self-update policy
enabled = true
owner = "abhi-vmlinuz"
repo = "tquery"
binary = "tq"
public_key = "RW..."            # pinned trust anchor
health_command = ["--version"]
allow_package_replacement = false
keep_backup = true

[sign]
key = ""                  # empty falls back to the global key
```

### Payload files

`[payload].files` is the list shown in the TUI as **Settings -> Project -> Extra
Payload Files**. It contains paths relative to the repository root; directories
are expanded recursively when a tarball is built.

```toml
[payload]
files = ["man/", "completions/", "LICENSE", "assets/icon.png"]
install = ""             # reserved; currently unused
```

The TUI field shows exactly what is in this project's `ship.toml`. Empty means
empty - there are no hidden default payload entries. On `ship init` / `ship add`,
detection seeds it only when the field is absent:

| Adapter | Auto-detected payload |
| --- | --- |
| `go` | `man/` and `completions/` when those directories exist |
| `rust` | `README.md`, `LICENSE`, `completions` when they exist |
| `shell` | each `*.sh` script |
| `node`, `python`, `generic` | none |

To add more in the TUI: select **Extra Payload Files**, press `Enter` to edit,
enter a comma-separated list such as
`man/,completions/,LICENSE,assets/icon.png`, press `Enter` to apply, then `w` to
save `ship.toml`.

Scope:

- `[payload].files` applies to **tarball archives only** (`bundle` and `per-bin`).
  With `per-bin`, the payload is placed in the first archive per target.
- It does not apply to `flat` raw binaries.
- It does not apply to native `.deb`, `.rpm` or `.xbps` packages. Those use the
  conventional per-binary discoveries plus `[package].files`, documented in
  **Native package payload, scripts and accounts** below.

Examples of files a real package may need beyond man pages and completions:

- **Desktop GUI app**: `.desktop` launcher, icons, AppStream metadata, D-Bus
  or polkit policy files.
- **Daemon/agent**: systemd unit files, environment templates, tmpfiles.d
  entries, udev rules, CA certificates, default config templates.
- **CLI with runtime data**: migrations, default themes/plugins, static web
  assets, licenses or changelogs.

### Native package payload, scripts and accounts

Native `.deb`, `.rpm` and `.xbps` packages always include the binary at
`/usr/bin/<binary>` and the conventional per-binary man/completion paths
discovered at the repository root by `pkgbuild.DiscoverExtras`:

| Source | Installed path |
| --- | --- |
| `man/<binary>.1` | `/usr/share/man/man1/<binary>.1` |
| `completions/<binary>.bash` | `/usr/share/bash-completion/completions/<binary>` |
| `completions/<binary>.fish` | `/usr/share/fish/vendor_completions.d/<binary>.fish` |
| `completions/<binary>.zsh` or `completions/_<binary>` | `/usr/share/zsh/site-functions/_<binary>` (deb remaps to `/usr/share/zsh/vendor-completions/_<binary>`) |

Additional payload files, configuration-file handling, maintainer scripts and
package-managed service accounts are configured under `[package]`:

```toml
[package]
group = "demo"   # optional: created idempotently in deb preinst / rpm %pre / xbps INSTALL
user = "demo"    # optional: created in group above (or a private group if group is empty)

[[package.files]]
source = "deploy/demo.service"
path = "usr/lib/systemd/system/demo.service"
mode = "0644"     # octal string; default 0644
config = false

[[package.files]]
source = "deploy/demo.conf"
path = "etc/demo/demo.conf"
mode = "0640"
config = true     # deb conffiles, rpm %config(noreplace), xbps conf_files

[[package.files]]
source = "assets"             # directories are expanded recursively
path = "usr/share/demo"

[package.scripts]
# deb control scripts
preinst = "packaging/preinst.sh"
postinst = "packaging/postinst.sh"
prerm = "packaging/prerm.sh"
postrm = "packaging/postrm.sh"
# rpm scriptlets
pre = "packaging/pre.sh"
post = "packaging/post.sh"
preun = "packaging/preun.sh"
postun = "packaging/postun.sh"
# xbps scripts
install = "packaging/install.sh"  # archive ./INSTALL; $ACTION is pre or post
remove = "packaging/remove.sh"    # archive ./REMOVE; $ACTION is pre or post
```

`[package].files` fields:

| Field | Meaning |
| --- | --- |
| `source` | Required. File or directory relative to the repo root (absolute paths are also accepted). Directories are walked recursively and keep their relative structure. |
| `path` | Install path relative to the filesystem root. A leading `/` is accepted. Defaults to `source`. For a file, a trailing `/` appends the source basename. |
| `mode` | Octal permission string such as `"0644"` or `"0755"`; defaults to `0644`. |
| `config` | Mark as a config file. Deb writes it to `conffiles`; rpm emits `%config(noreplace)`; xbps writes it in `files.plist`'s `conf_files` list with its sha256 and adds it to `props.plist` `conf_files`. |

Resolution rejects duplicate destination paths (including collisions with
discovered man/completion files), paths that escape the package root, and
payloads targeting `usr/bin/<binary>`. Missing sources, missing script files and
invalid octal modes fail before anything is built. Native packages include
configured payload for both `ship release` and `ship attach`, one package per
built binary. In a `[[components]]` workspace every binary's package receives
the same configured files, so use distinct package names or paths when the
files are package-specific.

`[package.scripts]` paths are relative to the repo root (or absolute).
Scripts that are configured but empty/omitted are not emitted. When `group` or
`user` is set, ship prepends idempotent account setup to the relevant install
script for each format:

- deb: `preinst`
- rpm: `%pre`
- xbps: `./INSTALL`

The generated setup uses `getent`, `groupadd --system`, and
`useradd --system --gid <group> --no-create-home --shell /usr/sbin/nologin`
(or `--user-group` when only `user` is set). Account names are restricted to
letters, digits, `_` and `-`, starting with a letter or `_`, max 32 characters.
Custom script content is preserved after the generated block. Systemd units are
only installed as files; ship does not run `systemctl enable` or `daemon-reload`,
and does not GPG-sign packages or generate apt/dnf repository metadata.

## Multiple binaries and mixed-language workspaces

Use `adapter = "multi"` when one repository builds several binaries, possibly
from different languages. Each unit is a `[[components]]` entry:

```toml
name = "nexus"
forge = "github"
owner = "abhi-vmlinuz"
repo = "nexus-framework"
prerelease = "beta"

[build]
adapter = "multi"
targets = ["linux/amd64", "linux/arm64"]
asset = "flat"          # raw binaries: <binary>-<os>-<arch>

[[components]]
name = "nexus-cli"
path = "nexus-cli"
adapter = "go"
bins = ["nexus-cli=github.com/abhi-vmlinuz/nexus-framework/nexus-cli"]

[[components]]
name = "nexus-engine"
path = "nexus-engine"
adapter = "go"
bins = ["nexus-engine=github.com/abhi-vmlinuz/nexus-framework/nexus-engine/cmd"]

[[components]]
name = "nexus-installer"
path = "nexus-installer"
adapter = "go"
bins = ["nexus-installer=github.com/abhi-vmlinuz/nexus-framework/nexus-installer"]

[[components]]
name = "nexus-node-agent"
path = "nexus-node-agent"
adapter = "rust"
```

Each component field:

| Field | Meaning |
| --- | --- |
| `name` | Component name shown in logs and status |
| `path` | Directory relative to the repo root; the adapter runs there |
| `adapter` | `go`, `rust`, `node`, `python`, `shell` or `generic` |
| `bins` | Go: `name=import/path` pairs to compile. Other adapters generally derive artifact names themselves (`generic` may use it for clarity) |
| `command` | `generic` adapter command, run in `path` with `VERSION`, `TARGET_OS`, `TARGET_ARCH` and `OUT_DIR` exported |
| `env` | Extra environment variables for this component, combined with `[build].env` |

How component binaries are named:

- **Go**: each entry in `bins` (`nexus-cli=...`) produces an artifact named `nexus-cli`.
- **Rust**: the artifact name comes from `[package].name` in the component’s `Cargo.toml`; no `bins` entry is needed.
- **Node**: runs `npm run build` if present, then takes every file from `dist/`; artifact names are the file basenames.
- **Python**: runs `uv build`; artifact names come from the build output.
- **Shell**: every `*.sh` in the component directory becomes an artifact named after the script.
- **Generic**: executable files written by `command` into `OUT_DIR` become artifacts named after the files.

Top-level `[build].targets` is applied to every component. `asset` controls
the release layout across all components:

- `bundle` (or empty): one `<project>_<version>_<os>_<arch>.tar.gz` containing every component binary.
- `per-bin`: one `<binary>_<version>_<os>_<arch>.tar.gz` per component binary.
- `flat`: raw `<binary>-<os>-<arch>` files, one per component binary.

Native package formats (`[package].formats = ["deb", "rpm", "xbps"]`) are
built one package per component binary, named after that binary. Man pages and
completions are discovered per binary at the repository root, for example
`man/nexus-cli.1` and `completions/nexus-cli.bash`.

### Auto-detection

`ship init` and `ship add` detect a workspace automatically when the repo root
has no `go.mod`, `Cargo.toml`, `package.json` or `pyproject.toml`: they scan
immediate subdirectories for those manifests and create `[[components]]` entries
for Go, Rust, Node and Python. Hidden directories and `vendor`, `node_modules`,
`target`, `dist`, `testdata` and `.git` are ignored. Shell and generic
components must be added manually.

If the root itself has a language manifest, ship treats the repo as a
single-language project unless you explicitly configure `[[components]]` in
`ship.toml`.

Useful checks before pushing a release:

```sh
ship status nexus --json        # lists every component, adapter and bins
ship release --dry-run          # shows which components and targets would build
```

Global settings live in `~/.config/ship/config.toml`; the project registry in
`~/.config/ship/projects.toml`. Global update preferences:

```toml
[update]
auto_check = false       # background checks only; never auto-install
check_interval = "daily" # hourly | daily | weekly
channel = "stable"       # stable | beta
```

See the shared policy at `~/projects/UPDATE-POLICY.md` for the trust model and install rules.

## See also

- `man ship`
- Design: `docs/superpowers/specs/2026-12-20-ship-release-engine-design.md`