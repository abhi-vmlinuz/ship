## What changed

### TUI release and attach forms

- The release form now recalculates its tag preview live from `Bump`, `Prerelease id`, `Stable`, `Retag` and an explicit `Tag`.
  - Enabling `Stable` clears the prerelease id and previews the final tag (for example `v0.1.2-beta.3` becomes `v0.1.2`).
  - Disabling `Stable` restores the previous prerelease id, or the project default when none was entered.
  - Enabling `Retag existing tag` fills the tag with the latest existing tag; disabling it clears the auto-filled tag.
  - An empty tag field shows the derived tag as a placeholder instead of looking blank.
- `Left`/`Right` arrow keys now change toggle and choice values in release forms and in Settings when the right pane is focused.
- Choice fields such as `Bump` render as dropdown controls and open a single-select picker on `Enter`; `Space` still cycles values.
- The attach form now uses dropdowns for the fields that have fixed choices:
  - `Existing tag`: single-select dropdown of repository tags, sorted newest semver first.
  - `Formats`: multi-select dropdown with `tar.gz` locked.
  - `Notes file` stays a file browser and `Dry run` stays a toggle.

### Reliability and feature parity

- Global config, project registry, `ship.toml`, release journals, version files and the update-check cache are now written atomically (same-directory temp file, `fsync`, `chmod`, atomic rename, directory sync).
- `ship attach` now supports multi-component and flat releases. It maps published tarballs or flat assets back to each binary and target, builds one native package per binary with the same package names as `ship release`, and discovers man pages/completions per binary.
- The TUI target matrix now seeds configured non-tar package rows once, updates them from journal assets instead of duplicating them, and marks unbuilt configured formats as skipped when a journal exists.
- MCP `ship_release` now accepts `formats` and `notes_file`.
- MCP `ship_init_project` and the TUI init form now accept package formats.
- Attach form tags are collected from the repository and preserved in project rows.

### Documentation and tests

- Updated `docs/CLI.md` and the TUI design notes for the release form, attach form and multi-component attach behavior.
- Added regression tests for:
  - stable/prerelease tag preview transitions and restore behavior
  - retag auto-fill and cleanup
  - left/right arrow changes and choice dropdown pickers
  - attach tag/format dropdowns and resulting job specs
  - format-row seeding and deduplication
  - multi-component flat `attach`, including per-binary deb payloads
  - atomic state writes
  - MCP release/init option forwarding

## Verification

- `gofmt -l .`
- `go vet ./...`
- `go test ./...`
- `go test -race ./...`
- `go build -o bin/ship .`
