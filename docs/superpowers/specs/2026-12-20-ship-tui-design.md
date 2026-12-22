# ship TUI design

- **Date:** 2026-12-20
- **Status:** approved in conversation ("you define it")
- **Repo:** `~/projects/ship`

## Intent

Give ship an interactive face: a dashboard over every managed project where you can see state at a glance, filter, inspect, and run releases with live progress - without retyping commands. The CLI stays the source of truth; the TUI is a view over the same engine.

## Goals

- Dashboard: all registered projects with tag, dirty state, journal state, version drift.
- Detail pane for the selected project: path, branch/HEAD, adapter, targets, version sources, latest tag, last journal.
- Live log pane: streamed pipeline output and step progress while a job runs.
- Actions: release (with a confirm modal showing the exact plan), verify the latest release.
- Filter, help overlay, full-screen log view with scroll.
- Background refresh so the dashboard stays current without blocking input.
- Fully testable without a TTY: pure model + renderer; only a thin terminal layer is untested.

## Non-goals

- No mouse support.
- No editing of `ship.toml` inside the TUI.
- No multi-select or batch releases in v1.
- No GitLab/remote-machine views.
- The TUI never replaces CLI flags; everything it does has a CLI equivalent.

## Decisions

- **Dependency:** hand-rolled TUI on `golang.org/x/term` (raw mode, size) instead of bubbletea/lipgloss. Keeps the module at three deps total (`go-toml/v2`, `x/mod`, `x/term`) and keeps the state machine pure and testable. Cost: I own key decoding and redraw.
- **Architecture:** `Model.Update(msg) (Model, []Effect)` is pure; the runtime executes effects (refresh, start job) and feeds results back as messages. `Model.View()` renders a string. The terminal loop is the only impure part.
- **Shared engine:** the release orchestration moves from `internal/cli/release.go` to `internal/release.Run(ctx, Options)`, with the log as an `io.Writer`. The CLI and the TUI both call it; no duplicated pipeline logic.
- **Jobs:** one at a time. A job runs in a goroutine, writes log lines through an event writer, and posts step/done events to the model. While a job runs, conflicting actions are refused with a status line.
- **Live metrics:** a refresh effect every 3 seconds collects project rows and the selected detail off the UI goroutine and posts them back. No network calls in the refresh loop (`gh` is only consulted by explicit actions).
- **Rendering:** full-frame redraw on the alternate screen with explicit CRLF line endings (raw mode disables newline translation); every line is truncated to the terminal width.
- **Theme:** ship paints its own 256-color palette (soft text on a dark background) so the UI looks identical on light and dark terminals. Styles restore the base palette after each span instead of relying on a full reset, and are applied after layout, never inside padded content (ANSI would corrupt the width math). `NO_COLOR` disables all styling.

## Layout

```
 ship  v0.1.1  2 projects  1 dirty  job: idle
┌ projects ──────────┐┌ tquery ─────────────────────────────────────┐
│ > tquery    v0.1.3 ││ path     /home/elish4h/projects/tquery        │
│   ship      v0.1.1 ││ branch   main @ 7a8520f  dirty                │
│                    ││ adapter  go  targets linux/amd64,linux/arm64  │
│                    ││ latest   v0.1.3  release: no                 │
│                    ││ version  cmd/cli.go = 0.1.3                  │
│                    │└─────────────────────────────────────────────┘
│                    │┌ log ────────────────────────────────────────┐
│                    ││ [3/7] build ok (1.2s)                        │
│                    ││ built tq for linux/amd64                     │
│                    ││                                             │
└────────────────────┘└─────────────────────────────────────────────┘
 j/k move  / filter  r release  v verify  l log  ? help  q quit
```

## v2: full operations surface

Everything the CLI can do is reachable without retyping flags, and the UI is
styled after `ports` (box-drawn panes, colored statuses, footer key bar).

Screens: dashboard, release options form, settings, doctor, log, help.

The dashboard is the whole surface: a project column plus a pane grid -
pipeline steps, build target matrix, context info, artifacts, live logs and a
release notes preview - seeded from the newest journal when idle and updated
live while a release runs. `x` aborts a running job. The release form covers
every `ship release` flag (bump, tag, prerelease/stable, targets, asset mode,
draft, retag, dry-run, resume, publish-only, no-commit, notes file). Targets
and package formats are multi-select pickers in the release form; the chosen
values are passed as `--targets` and `--formats` without editing `ship.toml`.
After a release, targets that produced no journal asset are shown as skipped
instead of queued. The attach form uses a tag dropdown, a package-format
multi-select dropdown and an optional notes file picker. Settings uses target and format pickers for global defaults
and project overrides, then reloads the dashboard on save. Its Update category
toggles automatic update checks, their interval and channel, runs a check on
demand, installs an available update, rolls back the previous binary, and
shows the cached result. In Settings, Left/Right change choice and toggle values;
Left returns to the category pane from non-option fields. Automatic checks only
notify; installing an update stays an explicit action in the TUI, MCP or
`ship update`. Settings edits the global config and
the selected project's `ship.toml` in place (`w` writes them back). Doctor
reuses `internal/doctor`,
the same checks as `ship doctor`. Version editing reuses the version package.

The engine stays in the CLI: the TUI only assembles `release.Options`,
`release.VerifyOptions` and config writes.

## Keys

| Key | Action |
| --- | --- |
| `j`/`k`, arrows | move selection |
| `g`/`G` | first/last |
| `/` | filter (type, Enter apply, Esc cancel) |
| `r` | release selected project (confirm modal) |
| `v` | verify the latest release of the selected project |
| `l` | full-screen log (j/k scroll, Esc back) |
| `?` | help overlay |
| `Esc` | close modal / screen |
| `q`, `Ctrl-C` | quit |

In a confirm modal: `y` confirms, `n`/`Esc` cancels.

## Architecture

```
internal/tui/
  model.go    Model, messages, Update (pure), effects
  render.go   View(): header, panes, modal, help, log screen
  collect.go  gather project rows and detail (config, detect, version)
  job.go      run release/verify in a goroutine, stream events
  term.go     raw mode, key decoding, event loop (thin, untested)
internal/release/
  release.go  Run(ctx, Options) - extracted from the CLI
  verify.go    Verify(ctx, Options) - extracted from the CLI
internal/cli/
  release.go  flag parsing, calls release.Run
  verify.go   flag parsing, calls release.Verify
  tui.go      `ship tui` wiring
```

## Message flow

```
stdin ──► decodeKey ──► KeyMsg ──┐
ticker ─► Refresh effect ─► RefreshMsg ──┤──► Model.Update ──► Model + Effects
job ────► JobEventMsg ───────────────────┘         │
                                                  ▼
                            Effects: Refresh, StartJob (executed by term loop)
```

## Testing

- `model_test.go`: navigation, filter, modal, job events, screen transitions, quit.
- `render_test.go`: panes present, selection marker, no line wider than the width, footer hints per screen, modal, help.
- `collect_test.go`: temp registry + git repos produce rows with tags/dirty; detail lists version sources.
- `job_test.go`: a fake pipeline writer streams events; done event carries the error.
- `release` package: existing cli tests keep covering it after extraction (the e2e test already exercises the whole path).
- `term.go`: not unit tested; a smoke test runs `ship tui` under a pty (`script`) and checks it starts and quits cleanly.