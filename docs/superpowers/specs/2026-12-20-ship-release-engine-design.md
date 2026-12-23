# ship: release engine design

- **Date:** 2026-12-20
- **Status:** draft (approved in conversation, pending builder check)
- **Author:** Elish (with SubQ)
- **Repo:** `~/projects/ship` (working name)

## 1. Intent and why

Elish maintains a growing fleet of small CLI tools (`tquery`, `ports`, `jotter`, `acer-kbd`, `rxlsx-viewer`, ...) written in Go and Rust. Today each tool is built and installed by hand on every machine, with no update path and no release pipeline. GitHub Actions is blocked by a billing issue, so no CI can build or publish the artifacts.

The developer needs one repeatable, signed release flow that runs on his own machine and works the same for every project, existing and future, regardless of language.

There are two systems, deliberately separate:

1. **ship** - the developer-side release engine described here.
2. **Per-app updater** - each app checks, downloads, verifies and installs its own updates. That is a separate spec and not part of ship.

They meet at exactly one contract: the release asset layout (Section 9). ship publishes it; the app updaters consume it. ship never installs or updates tools.

## 2. Goals

- `ship add <path>` registers a git repo and auto-detects everything needed to release it.
- One command cuts a complete signed release: bump, build targets, package, checksum, sign, tag, push, publish.
- Identical workflow across Go, Rust and other languages, via adapters plus a generic escape hatch.
- Resumable after failure, dry-runnable before committing, scriptable with `--json`.
- A TUI over the same engine (`ship tui`), never a separate implementation.
- Works with GitHub, GitLab, and local-only providers.

## 3. Non-goals

- Running or triggering CI/CD pipelines.
- OAuth or token management: authentication is delegated to `gh` / `glab`.
- Client-side update or install of the tools.
- Managing system-level tools with udev/DKMS (e.g. `acer-kbd`); they stay local-only.
- Hosting artifacts anywhere other than the forge (or a local `dist/` directory).
- Windows and macOS targets for now; Linux only.
- A web UI.

## 4. Anti-goals (what would make this a failure)

- A second place that knows each tool's install layout. That knowledge stays in each app repo.
- Silent guessing during detection. Every assumption is printed and overridable.
- Engine logic living inside the TUI.
- Reusing or force-moving a tag.
- Storing forge tokens or signing keys in a repo.
- A release that half-succeeds with no way to see where it stopped.

## 5. Constraints

- Void Linux (runit), fish shell, `gh` authenticated as `abhi-vmlinuz`.
- Go and Rust toolchains are available locally; builds happen on this machine.
- Single maintainer; repos are small.
- Existing repos already encode build/install knowledge in Makefiles and `install.sh`. ship reads it for detection and payload hints but never executes it; `[build].command` is the escape hatch when a repo's own build must be used.
- No CI budget: the local machine is the build farm.

## 6. Approaches considered

**A. Client updater only.** Each tool gets a self-updater and that is the whole story.
Rejected: it answers "how do installed tools update" but not "how does a release get made, signed and published" - and without releases there is nothing to update.

**B. Source-build updater.** The updater clones a tag in `/tmp`, builds and installs.
Viable fallback, and good on the dev machine. Rejected as the primary path: every machine needs a toolchain, Rust rebuilds take minutes, and it makes the client complicated.

**C. Local build + signed assets on GitHub Releases.** The developer machine builds, signs and uploads; apps download verified binaries.
Chosen. No CI cost, the signing key never leaves the machine, other machines need no toolchain, and the Rust GUI becomes a fast download.

**D. TUI-first deployment manager.** A full screen app managing releases across forges.
Deferred, not rejected. The engine must exist as a CLI first (hooks, cron and scripts need it), so the TUI becomes a mode over it.

**Engine language.** Go chosen over Rust (slower to write, no benefit at this scale) and Python (worst option to distribute as a tool). Go gives a static binary, trivial cross-compilation, `os/exec` for `git`/`gh`/`cargo`, and bubbletea for the TUI. This is "best fit", not an objective ranking.

## 7. Decisions made

- D1: Engine first; the TUI is a mode over the same engine.
- D2: Written in Go.
- D3: GitHub, GitLab and `local` providers behind the provider interface.
- D4: Auth delegated to `gh` / `glab`; ship stores no tokens.
- D5: Adapters for Go, Rust, Node/TypeScript, Python, Shell, plus a generic command adapter.
- D6: Builds run locally; GitHub Releases is only the distribution endpoint.
- D7: Updating installed tools belongs to each app, not to ship.
- D8: Working name is `ship`.
- D9: Default targets are `linux/amd64` + `linux/arm64` for Go. Rust uses its native target until the arm64 rustup target and cross linker exist; `doctor` reports what each adapter can actually build.
- D10: Asset granularity is per project: `[build].asset = "bundle"` (default) or `"per-bin"`.

## 8. Architecture

### 8.1 Package layout

```
cmd/ship/              main, command wiring
internal/config/       global config, registry, project config
internal/detect/       repo/language/version-source detection
internal/adapter/      adapter interface + go, rust, node, python, shell, generic
internal/provider/     provider interface + github, gitlab, local
internal/pipeline/     release steps, journal, resume
internal/sign/         minisign wrapper, key handling
internal/notes/        changelog generation from commits
internal/ui/           terminal output, tables, prompts
```

### 8.2 Adapter interface

Adapters are conveniences that fill in defaults; the generic adapter means no language is ever blocked.

```go
type Target struct{ OS, Arch string } // canonical, e.g. {"linux", "amd64"}

type Adapter interface {
    Name() string
    Detect(dir string) (*Detection, bool)       // language files, build hints
    DefaultTargets() []Target
    VersionSources(dir string) []VersionSource  // regex files, ldflags, package manifests
    Build(ctx context.Context, p Project, t Target, outDir string) ([]Artifact, error)
    DefaultPayload(p Project) []string
}
```

Adapters own the build: they cross-compile directly (`go build` with `GOOS/GOARCH`, `cargo build --target`). A repo's `Makefile` is not invoked; `[build].command` in `ship.toml` overrides the adapter when a project needs its own recipe. `install.sh` is payload, never executed by ship.

`Detection` carries what was found plus warnings (e.g. "Makefile install target exists", "no tags yet", "Rust target aarch64 not installed"). `VersionSource` is one of: regex file, build-time injection (`-ldflags`), or command (`git describe`). Target mapping stays inside each adapter: canonical `linux/amd64` maps to Go's `GOOS/GOARCH` and Rust's `x86_64-unknown-linux-gnu`.

### 8.3 Provider interface

```go
type Provider interface {
    Name() string
    AuthStatus(ctx context.Context) error
    ReleaseExists(ctx context.Context, tag string) (bool, error)
    CreateRelease(ctx context.Context, r Release) error
    UploadAsset(ctx context.Context, tag, path string) error
}
```

`github` shells out to `gh release ...`; `gitlab` to `glab release ...`; `local` writes assets to `dist/` and does nothing else.

### 8.4 Pipeline and journal

The release is a sequence of idempotent steps (Section 13), each journaled to
`~/.local/state/ship/<project>/<tag>.json` with status, timestamps, log path and artifact hashes. `--resume` re-enters at the first incomplete step; `--publish-only` runs the upload steps only.

## 9. Client contract (asset layout)

This is the contract the per-app updaters rely on.

- Tag: `vX.Y.Z` (semver, signed).
- Assets per release:
  - `<name>_<version>_<os>_<arch>.tar.gz` - version without the leading `v`, one archive per target. The root directory is the archive name minus `.tar.gz`. Inside it: the binaries under their configured names (the first is the primary), and payload files (man pages, completions, `install.sh` if configured) at their repo-relative paths. Binaries and payload must not collide; detection reports a collision as an error. With `[build].asset = "per-bin"` the release instead carries one archive per binary per target, named `<bin>_<version>_<os>_<arch>.tar.gz`; the payload attaches to the project's primary binary. The default is `"bundle"`.
  - `checksums.txt` - sha256 of every asset, sorted.
  - `checksums.txt.minisig` - minisign signature over `checksums.txt`.
  - `release.json` (optional) - `{name, version, commit, targets, built_at}` for updaters that want metadata without parsing the tag.
- Updaters verify the minisign signature over `checksums.txt` with an embedded public key, then the hash of the asset they downloaded, then install atomically (temp file in the destination directory + rename).

## 10. Configuration and state

**Global config** `~/.config/ship/config.toml`:

```toml
[build]
concurrency = 4
targets = ["linux/amd64", "linux/arm64"]

[sign]
key = "~/.config/ship/minisign.key"
public_key = "RWQ..."

[providers.github]
cli = "gh"
```

**Registry** `~/.config/ship/projects.toml`:

```toml
projects = ["/home/elish4h/projects/tquery", "/home/elish4h/projects/ports"]
```

**Project config** `ship.toml`, committed in each repo. Detected defaults are written on `ship add`; only overrides are needed:

```toml
name = "tquery"
forge = "github"
owner = "abhi-vmlinuz"
repo = "tquery"

[build]
adapter = "go"
targets = ["linux/amd64", "linux/arm64"]
env = ["CGO_ENABLED=0"]
asset = "bundle" # or "per-bin"

[version]
files = [{ path = "cmd/cli.go", pattern = 'const Version = "{{version}}"' }]
ldflags = "-X main.version={{version}}"

[payload]
files = ["man/tq.1", "completions/"]
install = ""

[sign]
key = "~/.config/ship/minisign.key"
```

**State** `~/.local/state/ship/`: journals, build logs, `history.jsonl`.

## 11. Detection (`ship add` / `ship scan`)

Reports what it found; nothing is assumed silently:

- `.git` at the path; remote parsed from both `git@host:owner/repo.git` and `https://host/owner/repo.git`; forge inferred from host.
- Language/build: `go.mod`, `Cargo.toml`, `package.json`, `pyproject.toml`, `Makefile` targets (`build`, `install`), `install.sh`.
- Tags: latest semver, current branch, dirty state, HEAD commit.
- Version source: `-ldflags -X`, hardcoded `const Version`, `Cargo.toml`, `package.json`, `pyproject.toml`, `git describe`.
- Auth: `gh auth status`, `glab auth status`.
- Existing release for the latest tag.
- Possible targets: Go any; Rust only installed targets.

Output: a summary table plus a `[check]` list of what needs a decision (targets, payload, signing key, version files) before the first release.

## 12. Commands and UX

```
ship add <path> [--name] [--forge]         detect + register
ship scan <dir>                           discover .git repos under a directory
ship ls [--json]                          all projects: tag, release state, dirty
ship status [project]                     detail: detection, version sources, step state
ship doctor                              toolchains, keys, auth, per-project problems
ship version [project] [show|set X.Y.Z]    read/bump across version files
ship release [project] [--bump patch|minor|major|--tag vX.Y.Z]
             [--targets linux/amd64,linux/arm64] [--draft] [--dry-run] [--yes]
             [--notes-file FILE] [--resume] [--publish-only] [--no-commit]
ship verify [project] [--tag TAG]          re-download and verify signature + checksums
ship log [project] [-n 10]                 release history
ship init [--lang go|rust|...]             wire the convention into a new/existing repo
ship tui                                  TUI mode
```

- Human tables by default; `--json` on every command for scripts.
- Logs and progress on stderr; data on stdout.
- `--dry-run` prints the exact commands without running them.
- Exit codes: 0 success, 1 failure, 2 usage error.
- Destructive actions (publish, push) confirm interactively unless `--yes`.
- `ship release` publishes immediately after confirmation; `--draft` creates a draft instead.

## 13. Release pipeline

Steps, each journaled:

1. **Preflight** - clean tree, on default branch, tag unused, auth ok, toolchain ok, targets available, signing key unlocks.
2. **Bump** - patch version files (regex per file), commit `chore(release): vX.Y.Z`. Committing is the default: the tag then points at a clean, versioned commit and `--resume` always restarts from a clean tree. With `--no-commit` the preflight clean-tree rule is relaxed only for steps the journal already marks done.
3. **Build** - per target, parallel up to `--concurrency`, version injected as the tag. A failed build aborts before anything is pushed.
4. **Package** - `bundle`: one tarball per target with every binary and the payload; `per-bin`: one tarball per binary per target, payload on the primary binary.
5. **Checksum + sign** - `checksums.txt`, then `minisign -S`.
6. **Tag + push** - signed tag, push commit and tag.
7. **Publish** - notes from commits since the last tag (conventional-commit groups, editable, `--notes-file` overrides), then create the release and upload assets (`--draft` supported).
8. **Verify** - optional immediate re-download and check.

Ordering rule: build and sign happen before the tag is pushed, so a failed build leaves no tag behind. If publishing fails after the push, `--publish-only` retries without rebuilding. Tags are never reused or force-moved unless `--retag` is passed, which force-moves the tag and overwrites existing release assets after build and sign succeed.

## 14. Signing and trust

- minisign keypair; secret key at `~/.config/ship/minisign.key` (0600), never in a repo.
- `checksums.txt` is signed, covering every asset.
- The matching public key is embedded in each app's updater at build time.
- `ship verify` checks a published release against the configured public key.
- Release tags are SSH-signed with the existing ed25519 key already on GitHub (`gpg.format=ssh`). If signing is not configured, preflight warns and creates an annotated tag, and `doctor` flags it.
- Passphrase handling is minisign's own (terminal prompt). Unattended runs require a passphrase-less key stored 0600; interactive runs use a protected key. ship never stores the passphrase.
- The per-app updater spec lives alongside this document in `docs/` for now.

## 15. Providers

- `github`: `gh release view/create/edit/upload/download`, auth via `gh auth status`.
- `gitlab`: `glab release view/create/upload/download`, auth via `glab auth status`; release notes edits use `glab release create --notes-file -` because glab has no `release edit`. GitLab releases have no draft or prerelease flags, so `--draft` and prerelease marking are no-ops there (the tag keeps its prerelease suffix).
- `local`: writes signed assets to `dist/` for testing and for tools that are not published.

## 16. Testing strategy

- Unit: remote-URL parsing table (ssh/https, GitHub/GitLab), semver, config load/merge, detection fixtures (tiny fake repos per language), notes grouping, target mapping.
- Golden: generated release notes and asset layout.
- Integration: temp git repo + stub `gh`/`glab` scripts on `PATH` that record invocations; assert full pipeline, `--dry-run` output, dirty-tree refusal, failure-then-`--resume`, and `--publish-only`.

## 17. Milestones

- M1: skeleton, config, registry, detection (Go/Rust/generic), `add`, `scan`, `ls`, `status`, `doctor`.
- M2: `version`, build/package/checksum/sign with the `local` provider, `--dry-run`.
- M3: GitHub provider, notes generation, publish (draft).
- M4: journal, `--resume`, `--publish-only`, `verify`, `log`.
- M5: Node/Python/Shell adapters.
- M6: TUI.

## 18. Open questions

None. Resolved in conversation:

- Targets: `linux/amd64` + `linux/arm64` by default for Go. Rust defaults to the native target and gains arm64 once the rustup target and cross linker are installed; `doctor` reports what each adapter can build.
- `acer-kbd` is out of scope; system-level tools stay local-only.
- Unattended signing is supported by using a passphrase-less key; interactive signing uses minisign's prompt.

Settled during the builder check: archive layout, adapters own the build (`install.sh` is payload only), bump commits by default, immediate publish with `--draft` opt-in, SSH-signed tags, updater spec stays in `docs/`.

## 19. What's left to the builder

Package boundaries, exact TOML schema details, journal format, prompt style, table rendering, and the order of implementation inside each milestone. The adapter and provider interfaces above are the seams; everything else can move.