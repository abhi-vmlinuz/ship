## What changed

### TUI

- **Startup update notification**: when the cached update check shows a newer release, a full-width `UPDATE AVAILABLE` banner is shown on the dashboard and Settings screens. It only reports the update and never installs automatically.
- **`Attach` is now labelled `Edit Release`** across the dashboard footer, help screen, Settings action, form title and TUI job log. The CLI command remains `ship attach` for compatibility.
- **Edit Release errors on empty releases**: dry-run now reports that no released binaries were found instead of logging a misleading successful edit.
- **Verify now opens a tag picker**: pressing `v` (or Settings -> Release -> Verify Release) opens a form with a dropdown of the project's tags, defaulting to the latest tag, instead of immediately verifying only the latest release. An empty value or a project with no known tags falls back to the latest release.
- **Settings arrow-key navigation fixed**
  - On choice and toggle fields, `Left`/`Right` still change the value.
  - On text, readonly, multiselect and action fields, `Left` now returns focus to the category pane.
  - `Right` from the category pane focuses the settings fields pane.
  - `Tab`, `h` and `l` always switch panes.
  - Footer hints and docs were updated to match.
- **Running `ship` with no command now opens the TUI**, the same as `ship tui`.
  - In a non-terminal, `ship` prints the existing TUI hint and exits with status 1.
  - `ship --help` still prints the CLI usage.

### Packaging

- **Native package payload files, maintainer scripts and service accounts**
  - `[package].files` maps repository files or directories into deb, rpm and xbps packages (`source`, `path`, `mode`, `config`).
  - `config = true` emits deb `conffiles`, rpm `%config(noreplace)` and xbps `conf_files` (in `files.plist` with sha256 and `props.plist`).
  - `[package].scripts` supports deb `preinst`/`postinst`/`prerm`/`postrm`, rpm `pre`/`post`/`preun`/`postun`, and xbps `install`/`remove`.
  - `[package].group` and `[package].user` generate idempotent `getent`/`groupadd --system`/`useradd --system` setup in deb `preinst`, rpm `%pre` and xbps `./INSTALL`, merged before any custom script content.
  - Configured payload and scripts are used by both `ship release` and `ship attach`.
  - Duplicate destinations, traversal paths, binary conflicts, missing sources/scripts, invalid modes and invalid account names fail before building.
  - Conventional per-binary man pages and completions remain included automatically.
- **Semver prerelease versions now map to package-safe versions** for deb, rpm and xbps:
  - `0.1.3-beta` → `0.1.3~beta`
  - `0.1.3-beta.1` → `0.1.3~beta.1`
  - `0.1.3-alpha-1` → `0.1.3~alpha~1`
  - build metadata such as `+ci` is dropped for package ordering
- This keeps prereleases sorted **before** the final release and avoids putting an illegal `-` in RPM `Version:`.
- The mapping is applied centrally in `pkgbuild.Build`, so both `ship release` and `ship attach` use it.
- Tarball and release asset names keep the original semver release version.

### Release and verification

- **`ship release --retag --notes-file FILE`** now replaces the existing release description during publish (`PublishStep` calls `EditRelease`). Without `--notes-file`, existing notes stay untouched even when assets are overwritten.
- **`ship verify` hardening**
  - Uses the in-process native minisign verifier (`sign.VerifyMinisignFile`), matching `ship update`; the external `minisign` binary is no longer required.
  - Validates every checksum line (64-character sha256, safe basename with no path separators or traversal, no duplicate entries).
  - Fails when a downloaded asset other than `checksums.txt`/`checksums.txt.minisig` is not listed in `checksums.txt`.
- **Update checks avoid GitHub rate limits**: `ship update` and the TUI update check resolve a token from `GITHUB_TOKEN`, then `GH_TOKEN`, then `gh auth token`, send it only in memory, and report rate-limit failures with reset time and setup hints.
- **Docs cleanup**: documented payload files, native package payload/scripts/accounts, multi-component workspaces, the TUI verify picker, and the fact that GitLab releases have no draft/prerelease flags (those options are no-ops on GitLab). Removed stale "GitLab later" / "TUI later" wording from the design and plan docs.

### Documentation and tests

- Updated `docs/CLI.md`, `README.md`, `man/ship.1`, the payload/package docs and the TUI design notes.
- Added tests for:
  - bare `ship` opening the TUI
  - Settings pane navigation from non-option fields
  - `Edit Release` labels in the footer, help, Settings and form title
  - prerelease package-version mapping and deb/rpm/xbps output names
  - native package payload resolution, config files, scripts, generated accounts and path validation across deb/rpm/xbps
  - `--retag --notes-file` release-notes updates
  - native minisign verification, strict checksum validation and unlisted-asset rejection
  - TUI verify tag picker and settings action

## Verification

- `gofmt -l .`
- `go vet ./...`
- `go test ./...`
- `go test -race ./...`
- `go build -o bin/ship .`
