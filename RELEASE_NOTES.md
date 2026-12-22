## What changed

### TUI

- **`Attach` is now labelled `Edit Release`** across the dashboard footer, help screen, Settings action, form title and TUI job log. The CLI command remains `ship attach` for compatibility.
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

- **Semver prerelease versions now map to package-safe versions** for deb, rpm and xbps:
  - `0.1.3-beta` → `0.1.3~beta`
  - `0.1.3-beta.1` → `0.1.3~beta.1`
  - `0.1.3-alpha-1` → `0.1.3~alpha~1`
  - build metadata such as `+ci` is dropped for package ordering
- This keeps prereleases sorted **before** the final release and avoids putting an illegal `-` in RPM `Version:`.
- The mapping is applied centrally in `pkgbuild.Build`, so both `ship release` and `ship attach` use it.
- Tarball and release asset names keep the original semver release version.

### Documentation and tests

- Updated `docs/CLI.md`, `README.md`, `man/ship.1` and the TUI design notes.
- Added tests for:
  - bare `ship` opening the TUI
  - Settings pane navigation from non-option fields
  - `Edit Release` labels in the footer, help, Settings and form title
  - prerelease package-version mapping and deb/rpm/xbps output names

## Verification

- `gofmt -l .`
- `go vet ./...`
- `go test ./...`
- `go test -race ./...`
- `go build -o bin/ship .`
