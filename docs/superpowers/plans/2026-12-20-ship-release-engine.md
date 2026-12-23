# ship Release Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `ship`, a Go CLI that turns a git repo into a signed, published GitHub release: detect the project, bump versions, cross-build targets, package, checksum, sign, tag, push, publish, and resume safely after failures.

**Architecture:** Thin CLI (`internal/cli`) over focused packages: `config` (global/project/registry), `adapter` (per-language build recipes behind one interface), `detect` (remote + language detection), `artifact` (tarballs, checksums), `sign` (minisign), `provider` (GitHub/local), `pipeline` (journaled steps), `notes` (changelog), `ui` (tables/JSON). The TUI is a separate layer over the same engine; nothing here depends on it.

**Tech Stack:** Go 1.21+, `github.com/pelletier/go-toml/v2`, `golang.org/x/mod/semver`; shells out to `git`, `gh`, `minisign`, `go`, `cargo`.

**Spec:** `docs/superpowers/specs/2026-12-20-ship-release-engine-design.md`

## Global Constraints

- Linux only. Module `github.com/abhi-vmlinuz/ship`.
- Allowed dependencies: `github.com/pelletier/go-toml/v2`, `golang.org/x/mod`. Add nothing else without updating this plan.
- Never store forge tokens or passphrases. Auth is delegated to `gh` / `glab`.
- Never execute a repo's `Makefile` or `install.sh`.
- Tags are never reused or force-moved.
- Every command supports `--json`; progress and logs go to stderr, data to stdout.
- Asset names: `<name>_<version>_<os>_<arch>.tar.gz`, version without the leading `v`; `checksums.txt` sorted; signature `checksums.txt.minisig`.
- Config: `$XDG_CONFIG_HOME/ship` (default `~/.config/ship`). State: `$XDG_STATE_HOME/ship` (default `~/.local/state/ship`).
- Canonical targets are `os/arch` strings: `linux/amd64`, `linux/arm64`.

## Review Focus

These are the failure modes most likely to bite a real user. Each has a test in the owning task.

1. Releasing from a dirty tree or detached HEAD must refuse before any commit or tag is made. (Task 13)
2. An existing tag or existing release must refuse; nothing is overwritten or force-moved. (Task 13)
3. Payload paths that escape the archive (`../x`, `/abs`) must be rejected at packaging. (Task 10)
4. A version pattern matching zero or several places must error, never silently pick one. (Task 9)
5. Dry-run output must never print secret env values from a project's build config. (Task 13)

## Deferred (not in this plan)

Optional `release.json` asset and the per-app updater spec. The GitLab provider and TUI were implemented in follow-up work.

---

### Task 1: Module skeleton and CLI dispatch

**Files:**
- Create: `go.mod`, `main.go`, `internal/cli/cli.go`, `internal/cli/cli_test.go`

**Interfaces:**
- Produces: `cli.Run(args []string, stdout, stderr io.Writer) int`; package var `cli.Version = "dev"`.

- [ ] **Step 1: Write the failing tests**

`internal/cli/cli_test.go`:

```go
func TestRunVersion(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"--version"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got := out.String(); got != "ship dev\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunUnknownCommand(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"nope"}, &out, &errb); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errb.String(), "usage:") {
		t.Fatalf("stderr = %q", errb.String())
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/cli`
Expected: FAIL, `undefined: Run`.

- [ ] **Step 3: Implement**

`go.mod`: module `github.com/abhi-vmlinuz/ship`, `go 1.21`.

`internal/cli/cli.go`: `Version` var, `Run` switching on `args[0]` for `--version|version` (prints `ship <Version>`), `--help|-h|help` (prints usage, exit 0), and a `default` that prints `ship: unknown command %q` plus usage to stderr and returns 2. Empty args prints usage to stderr, returns 2. A `usage` const lists commands: `add scan ls status doctor version release verify log init`.

`main.go`: `func main() { os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr)) }`.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./... && go run . --version`
Expected: PASS, prints `ship dev`.

- [ ] **Step 5: Commit**

```bash
git add go.mod main.go internal/cli
git commit -m "feat: cli skeleton with version and usage"
```

### Task 2: Config paths, global config, registry

**Files:**
- Create: `internal/config/paths.go`, `internal/config/config.go`, `internal/config/registry.go`, `internal/config/config_test.go`

**Interfaces:**
- Produces: `ConfigDir() string`, `StateDir() string`, `LoadGlobal() (Global, error)`, `SaveGlobal(Global) error`, `LoadRegistry() ([]string, error)`, `SaveRegistry([]string) error`; types `Global{Build BuildConfig; Sign SignConfig}`, `BuildConfig{Concurrency int; Targets []string}`, `SignConfig{Key, PublicKey string}`.

- [ ] **Step 1: Write the failing tests**

```go
func TestConfigDirUsesXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg")
	if got := ConfigDir(); got != "/tmp/xdg/ship" {
		t.Fatalf("ConfigDir = %q", got)
	}
}

func TestLoadGlobalDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	g, err := LoadGlobal()
	if err != nil { t.Fatal(err) }
	if g.Build.Concurrency != 4 { t.Fatalf("concurrency = %d", g.Build.Concurrency) }
	if strings.Join(g.Build.Targets, ",") != "linux/amd64,linux/arm64" { t.Fatalf("targets = %v", g.Build.Targets) }
}

func TestRegistryRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SaveRegistry([]string{"/a", "/b", "/a"}); err != nil { t.Fatal(err) }
	got, err := LoadRegistry()
	if err != nil { t.Fatal(err) }
	if strings.Join(got, ",") != "/a,/b" { t.Fatalf("registry = %v", got) }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/config`
Expected: FAIL, undefined symbols.

- [ ] **Step 3: Implement**

`paths.go`: `ConfigDir`/`StateDir` honor `XDG_CONFIG_HOME`/`XDG_STATE_HOME`, else `$HOME/.config/ship` and `$HOME/.local/state/ship`.

`config.go`: `LoadGlobal` starts from defaults (`Concurrency: 4`, `Targets: {"linux/amd64","linux/arm64"}`), decodes `config.toml` if present (TOML into a struct; ignore `fs.ErrNotExist`), returns. `SaveGlobal` mkdirs and writes TOML.

`registry.go`: `projects.toml` with `projects = [...]`; `SaveRegistry` dedupes preserving order.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/config`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/config go.mod go.sum
git commit -m "feat: config paths, global config and project registry"
```

### Task 3: Project config

**Files:**
- Create: `internal/config/project.go`, `internal/config/project_test.go`

**Interfaces:**
- Consumes: nothing from later tasks.
- Produces: `Project{Name, Forge, Owner, Repo, Path string; Build ProjectBuild; Version ProjectVersion; Payload ProjectPayload; Sign ProjectSign}`, `ProjectBuild{Adapter, Command, Asset string; Targets, Env, Bins []string}`, `ProjectVersion{Files []VersionFile; LDFlags string}`, `VersionFile{Path, Pattern string}`, `ProjectPayload{Files []string; Install string}`, `ProjectSign{Key string}`, `LoadProject(dir string) (Project, error)`, `SaveProject(dir string, p Project) error`.

- [ ] **Step 1: Write the failing tests**

```go
func TestLoadProjectConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ship.toml"), []byte(`
name = "tquery"
forge = "github"
owner = "abhi-vmlinuz"
repo = "tquery"

[build]
adapter = "go"
targets = ["linux/amd64"]
bins = ["tq=."]

[version]
ldflags = "-X main.version={{version}}"
files = [{ path = "cmd/cli.go", pattern = 'const Version = "{{version}}"' }]

[payload]
files = ["man/tq.1"]
`), 0o644)
	p, err := LoadProject(dir)
	if err != nil { t.Fatal(err) }
	if p.Name != "tquery" || p.Build.Adapter != "go" || len(p.Version.Files) != 1 {
		t.Fatalf("project = %+v", p)
	}
	if p.Version.Files[0].Pattern != `const Version = "{{version}}"` { t.Fatalf("pattern = %q", p.Version.Files[0].Pattern) }
}

func TestLoadProjectRejectsUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ship.toml"), []byte("nmae = \"typo\"\n"), 0o644)
	if _, err := LoadProject(dir); err == nil {
		t.Fatal("want error for unknown key")
	}
}

func TestSaveProjectRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in := Project{Name: "x", Build: ProjectBuild{Adapter: "go", Bins: []string{"x=."}}}
	if err := SaveProject(dir, in); err != nil { t.Fatal(err) }
	out, err := LoadProject(dir)
	if err != nil { t.Fatal(err) }
	if out.Name != "x" || out.Build.Bins[0] != "x=." { t.Fatalf("out = %+v", out) }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/config -run Project`
Expected: FAIL, undefined.

- [ ] **Step 3: Implement**

TOML struct tags matching the spec's example (`toml:"..."`). `LoadProject` uses a `toml.Decoder` with `DisallowUnknownFields()` so typos fail loudly. `SaveProject(dir, p)` writes `ship.toml` via `toml.Marshal`. Keep `Path` field set to `dir` on load, tagged `toml:"-"`.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/config`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/config
git commit -m "feat: project ship.toml loading with strict keys"
```

### Task 4: Adapter interface and Go adapter

**Files:**
- Create: `internal/adapter/adapter.go`, `internal/adapter/go.go`, `internal/adapter/go_test.go`, `internal/adapter/testdata/goproj/go.mod`, `internal/adapter/testdata/goproj/main.go`

**Interfaces:**
- Consumes: `config.Project` from Task 3.
- Produces: `Target{OS, Arch string}`, `ParseTarget(string) (Target, error)`, `(Target) String() string`, `VersionKind`, `VersionSource{Kind VersionKind; Path, Pattern, Command string}`, `Artifact{Path, Name string}`, `Detection{Adapter, Language string; VersionSources []VersionSource; Payload, Bins, Warnings []string}`, `BuildRequest{Project config.Project; Target Target; Version, OutDir string}`, `Adapter` interface (`Name() string; Detect(dir string) (*Detection, bool); DefaultTargets() []Target; Build(ctx context.Context, req BuildRequest) ([]Artifact, error)`), `Detect(dir string) (*Detection, Adapter, bool)`, `Get(name string) (Adapter, bool)`.

- [ ] **Step 1: Write the failing tests**

`internal/adapter/go_test.go`:

```go
func TestParseTarget(t *testing.T) {
	tg, err := ParseTarget("linux/amd64")
	if err != nil || tg != (Target{OS: "linux", Arch: "amd64"}) { t.Fatalf("%v %v", tg, err) }
	if _, err := ParseTarget("linux"); err == nil { t.Fatal("want error") }
}

func TestGoDetect(t *testing.T) {
	d, a, ok := Detect("testdata/goproj")
	if !ok || a.Name() != "go" { t.Fatalf("ok=%v adapter=%v", ok, a) }
	if d.Language != "go" { t.Fatalf("language = %q", d.Language) }
	if len(d.Bins) != 1 { t.Fatalf("bins = %v", d.Bins) }
}

func TestGoBuildCrossCompiles(t *testing.T) {
	p := config.Project{Name: "hello", Build: config.ProjectBuild{Bins: []string{"hello=."}}}
	arts, err := Get("go").Build(context.Background(), BuildRequest{
		Project: p, Target: Target{OS: "linux", Arch: "arm64"}, Version: "1.2.3", OutDir: t.TempDir(),
	})
	if err != nil { t.Fatal(err) }
	f, _ := os.Open(arts[0].Path)
	ef, err := elf.NewFile(f)
	if err != nil { t.Fatal(err) }
	if ef.Machine != elf.EM_AARCH64 { t.Fatalf("machine = %v", ef.Machine) }
}
```

Fixtures: `testdata/goproj/go.mod` (`module example.com/hello`, `go 1.21`) and `main.go` (`package main; func main(){}`).

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/adapter`
Expected: FAIL, undefined.

- [ ] **Step 3: Implement**

`adapter.go`: the types above plus an internal `var all = []Adapter{}` registry with `Register(a Adapter)` called from `init()` in each adapter file; `Detect` returns the first matching adapter; `Get` looks up by name.

`go.go`:
- `Detect`: true when `go.mod` exists. `Language: "go"`. Bins via `go list -f '{{if eq .Name "main"}}{{.ImportPath}}{{end}}' ./...`; name is the last path element (root package gets the directory's base name), formatted `name=importPath`. Version sources: scan `*.go` for `(?m)^\s*(?:const|var)\s+[Vv]ersion\s*=\s*"([^"]+)"` (regex source), and if a `Makefile` contains `-X `, add an ldflags source with the Makefile line as pattern. Payload: existing `man/`, `completions/` dirs if present.
- `DefaultTargets`: `{linux/amd64}, {linux/arm64}`.
- `Build`: for each `name=pkg` in `req.Project.Build.Bins`, run `go build -trimpath -o <OutDir>/<name> <pkg>` with env `GOOS`, `GOARCH`, `CGO_ENABLED=0` plus `req.Project.Build.Env`; when `LDFlags` is set, replace `{{version}}` with `req.Version` and pass `-ldflags`. Error when `Bins` is empty. Return one `Artifact` per bin.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/adapter`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/adapter
git commit -m "feat: adapter interface and Go adapter with cross-compilation"
```

### Task 5: Rust adapter

**Files:**
- Create: `internal/adapter/rust.go`, `internal/adapter/rust_test.go`, `internal/adapter/testdata/rustproj/Cargo.toml`, `internal/adapter/testdata/rustproj/src/main.rs`

**Interfaces:**
- Consumes: `Adapter`, `BuildRequest`, `Target` from Task 4.
- Produces: adapter named `"rust"`; target mapping `linux/amd64` -> `x86_64-unknown-linux-gnu`, `linux/arm64` -> `aarch64-unknown-linux-gnu`.

- [ ] **Step 1: Write the failing tests**

```go
func TestRustDetect(t *testing.T) {
	d, a, ok := Detect("testdata/rustproj")
	if !ok || a.Name() != "rust" { t.Fatalf("ok=%v a=%v", ok, a) }
	if d.VersionSources[0].Path != "Cargo.toml" { t.Fatalf("sources = %+v", d.VersionSources) }
}

func TestRustTripleMapping(t *testing.T) {
	if got := rustTriple(Target{OS: "linux", Arch: "arm64"}); got != "aarch64-unknown-linux-gnu" {
		t.Fatalf("triple = %q", got)
	}
}

func TestRustBuildHost(t *testing.T) {
	if _, err := exec.LookPath("cargo"); err != nil { t.Skip("cargo not installed") }
	dir := t.TempDir()
	copyDir(t, "testdata/rustproj", dir)
	p := config.Project{Name: "rustproj", Path: dir}
	arts, err := Get("rust").Build(context.Background(), BuildRequest{
		Project: p, Target: hostTarget(t), Version: "0.1.0", OutDir: t.TempDir(),
	})
	if err != nil { t.Fatal(err) }
	if _, err := os.Stat(arts[0].Path); err != nil { t.Fatal(err) }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/adapter -run Rust`
Expected: FAIL.

- [ ] **Step 3: Implement**

`rust.go`:
- `Detect`: `Cargo.toml` exists; version source `^version\s*=\s*"{{version}}"` on `Cargo.toml`; payload: `README.md`, `LICENSE`, plus `completions/` if present.
- `DefaultTargets`: only the host target (read `rustc -vV`, line `host: <triple>`; map triple back to canonical; error/warn when `rustc` missing).
- `Build`: `cargo build --release --target <triple>` in `req.Project.Path`; artifact is `target/<triple>/release/<cargo name>` (read `[package] name` from Cargo.toml); copy to `OutDir`.
- `rustTriple(Target) string` with the two mappings above; unknown combinations error.
- `hostTarget() (Target, error)` exported inside the package for tests.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/adapter`
Expected: PASS (Rust build test may skip without cargo).

- [ ] **Step 5: Commit**

```bash
git add internal/adapter
git commit -m "feat: Rust adapter with host-target default"
```

### Task 6: Remaining adapters (generic, Node, Python, Shell)

**Files:**
- Create: `internal/adapter/generic.go`, `internal/adapter/node.go`, `internal/adapter/python.go`, `internal/adapter/shell.go`, `internal/adapter/others_test.go`, fixtures under `internal/adapter/testdata/{nodeproj,pyproj,shellproj}`

**Interfaces:**
- Consumes: Task 4 types.
- Produces: adapters named `"generic"`, `"node"`, `"python"`, `"shell"`.

- [ ] **Step 1: Write the failing tests**

```go
func TestNodeDetect(t *testing.T) {
	d, a, ok := Detect("testdata/nodeproj")
	if !ok || a.Name() != "node" { t.Fatalf("ok=%v a=%v", ok, a) }
	if d.VersionSources[0].Path != "package.json" { t.Fatalf("sources = %+v", d.VersionSources) }
}

func TestPythonDetect(t *testing.T) {
	_, a, ok := Detect("testdata/pyproj")
	if !ok || a.Name() != "python" { t.Fatalf("ok=%v a=%v", ok, a) }
}

func TestShellDetect(t *testing.T) {
	_, a, ok := Detect("testdata/shellproj")
	if !ok || a.Name() != "shell" { t.Fatalf("ok=%v a=%v", ok, a) }
}

func TestGenericBuildRunsCommand(t *testing.T) {
	out := t.TempDir()
	p := config.Project{Name: "g", Path: t.TempDir(), Build: config.ProjectBuild{
		Command: `printf '#!/bin/sh\necho hi\n' > "$OUT_DIR/g" && chmod +x "$OUT_DIR/g"`,
	}}
	arts, err := Get("generic").Build(context.Background(), BuildRequest{
		Project: p, Target: Target{OS: "linux", Arch: "amd64"}, Version: "1.0.0", OutDir: out,
	})
	if err != nil { t.Fatal(err) }
	if arts[0].Name != "g" { t.Fatalf("arts = %+v", arts) }
}
```

Fixtures: `nodeproj/package.json` (`{"name":"n","version":"1.0.0","scripts":{"build":"echo ok"}}`), `pyproj/pyproject.toml` (`[project]\nname = "p"\nversion = "1.0.0"`), `shellproj/hello.sh` (executable).

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/adapter -run 'Node|Python|Shell|Generic'`
Expected: FAIL.

- [ ] **Step 3: Implement**

- `node.go`: detect `package.json`; version source `"version": "{{version}}"`; `DefaultTargets` = host only (renderer target irrelevant); `Build` runs `npm run build` when a `build` script exists, else no-op; artifacts: `dist/` files or the package's `bin` entry.
- `python.go`: detect `pyproject.toml`; version source `^version\s*=\s*"{{version}}"`; `Build` runs `uv build --out-dir <OutDir>` (error if `uv` missing); artifacts are `*.whl`/`*.tar.gz`; targets: `{"any","any"}` is NOT allowed - use `Target{OS: "linux", Arch: "amd64"}` as a placeholder and warn that Python artifacts are platform-independent.
- `shell.go`: detect when a `*.sh` exists and no other adapter matched (register it last); payload is every `*.sh`; `Build` copies scripts to `OutDir` with mode 0755.
- `generic.go`: fallback adapter, always matches when nothing else did, with a warning `"generic adapter: set [build].command"`; `Build` runs `sh -c <Command>` with env `VERSION`, `TARGET_OS`, `TARGET_ARCH`, `OUT_DIR`; artifacts are every executable file in `OutDir` after the command, named by basename.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/adapter`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/adapter
git commit -m "feat: generic, Node, Python and Shell adapters"
```

### Task 7: Remote parsing, detection, `add` and `scan`

**Files:**
- Create: `internal/detect/remote.go`, `internal/detect/remote_test.go`, `internal/detect/detect.go`, `internal/cli/add.go`, `internal/cli/scan.go`, `internal/cli/add_test.go`

**Interfaces:**
- Consumes: `config` (Tasks 2-3), `adapter.Detect` (Task 4).
- Produces: `detect.ParseRemote(url string) (forge, owner, repo string, err error)`; `detect.Repo(dir string) (Repo, error)` with `Repo{Forge, Owner, Name, Remote, Tags []string, Branch string, Dirty bool, Head string}`; CLI commands `add` and `scan`.

- [ ] **Step 1: Write the failing tests**

```go
func TestParseRemote(t *testing.T) {
	cases := []struct{ in, forge, owner, repo string }{
		{"git@github.com:abhi-vmlinuz/tquery.git", "github", "abhi-vmlinuz", "tquery"},
		{"https://github.com/abhi-vmlinuz/ports.git", "github", "abhi-vmlinuz", "ports"},
		{"https://gitlab.com/u/p.git", "gitlab", "u", "p"},
	}
	for _, c := range cases {
		f, o, r, err := ParseRemote(c.in)
		if err != nil || f != c.forge || o != c.owner || r != c.repo {
			t.Fatalf("%q -> %q %q %q %v", c.in, f, o, r, err)
		}
	}
	if _, _, _, err := ParseRemote("not a url"); err == nil { t.Fatal("want error") }
}

func TestAddRegistersProject(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	repo := t.TempDir()
	run(t, repo, "git", "init", "-q")
	run(t, repo, "git", "remote", "add", "origin", "git@github.com:me/x.git")
	os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/x\n"), 0o644)

	var out, errb bytes.Buffer
	if code := Run([]string{"add", repo}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	paths, _ := config.LoadRegistry()
	if len(paths) != 1 || paths[0] != repo { t.Fatalf("registry = %v", paths) }
	if _, err := os.Stat(filepath.Join(repo, "ship.toml")); err != nil { t.Fatal(err) }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/detect ./internal/cli -run 'Remote|Add'`
Expected: FAIL.

- [ ] **Step 3: Implement**

- `ParseRemote`: strip `git@`/`ssh://`/`https://`, split host and path, trim `.git`, require owner and repo.
- `Repo(dir)`: `git remote get-url origin`, `git tag --list`, `git branch --show-current`, `git status --porcelain`.
- `cli/add.go`: resolve path (default cwd), verify `.git`, build the `Ship.toml` via `adapter.Detect`, fill name/forge/owner/repo, write only when absent, append to registry, print a summary and the `[check]` warnings.
- `cli/scan.go`: walk a directory for `.git`, print candidates; `--add` registers each.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/detect internal/cli
git commit -m "feat: repo detection with add and scan commands"
```

### Task 8: Output helpers, `ls` and `status`

**Files:**
- Create: `internal/ui/output.go`, `internal/ui/output_test.go`, `internal/cli/ls.go`, `internal/cli/status.go`

**Interfaces:**
- Consumes: `config` (Tasks 2-3), `detect.Repo` (Task 7).
- Produces: `ui.Table(w io.Writer, headers []string, rows [][]string)`, `ui.JSON(w io.Writer, v any) error`; CLI `ls` and `status` with `--json`.

- [ ] **Step 1: Write the failing tests**

```go
func TestTableAlignsColumns(t *testing.T) {
	var b strings.Builder
	Table(&b, []string{"NAME", "TAG"}, [][]string{{"tquery", "v0.1.3"}, {"x", "v1"}})
	want := "NAME    TAG\ntquery  v0.1.3\nx       v1\n"
	if b.String() != want { t.Fatalf("got %q", b.String()) }
}

func TestJSONIsStable(t *testing.T) {
	var b strings.Builder
	JSON(&b, struct{ A int `json:"a"` }{1})
	if b.String() != "{\"a\":1}\n" { t.Fatalf("got %q", b.String()) }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/ui`
Expected: FAIL.

- [ ] **Step 3: Implement**

`ui.Table` pads each cell to the column max width with two trailing spaces, trims the last column, joins with `\n` plus a final newline. `ui.JSON` uses `json.Encoder` with `SetEscapeHTML(false)`.

`cli/ls.go`: for each registry path load `ship.toml`, read tags/branch/dirty via `detect.Repo`, print columns `NAME FORGE LATEST DIRTY`. `--json` emits an array of structs. Missing config prints the path with `?` values instead of failing the whole listing.

`cli/status.go`: one project (arg or cwd): detection summary, version sources and current values, latest tag, branch, dirty, and whether a release exists (`gh release view`, reported as `unknown` when auth fails).

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./... && go run . ls`
Expected: PASS; table prints registered projects.

- [ ] **Step 5: Commit**

```bash
git add internal/ui internal/cli
git commit -m "feat: table/json output, ls and status"
```

### Task 9: `version` show/set

**Files:**
- Create: `internal/cli/version.go`, `internal/cli/version_test.go`, `internal/version/bump.go`, `internal/version/bump_test.go`

**Interfaces:**
- Consumes: `config.VersionFile` (Task 3).
- Produces: `version.Bump(path, pattern, newVersion string) error`; `version.Read(path, pattern string) (string, error)`; CLI `ship version [project]` and `ship version <project> set X.Y.Z`.

- [ ] **Step 1: Write the failing tests**

```go
func TestBumpExactlyOneMatch(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "v.go")
	os.WriteFile(f, []byte("const Version = \"0.1.0\"\n"), 0o644)
	if err := Bump(f, `const Version = "{{version}}"`, "0.2.0"); err != nil { t.Fatal(err) }
	got, _ := os.ReadFile(f)
	if string(got) != "const Version = \"0.2.0\"\n" { t.Fatalf("got %q", got) }
}

func TestBumpZeroMatchesFails(t *testing.T) {
	f := filepath.Join(t.TempDir(), "v.go")
	os.WriteFile(f, []byte("package x\n"), 0o644)
	if err := Bump(f, `const Version = "{{version}}"`, "1.0.0"); err == nil { t.Fatal("want error") }
}

func TestBumpManyMatchesFails(t *testing.T) {
	f := filepath.Join(t.TempDir(), "v.go")
	os.WriteFile(f, []byte("const Version = \"1\"\nconst Version = \"1\"\n"), 0o644)
	if err := Bump(f, `const Version = "{{version}}"`, "2.0.0"); err == nil { t.Fatal("want error") }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/version`
Expected: FAIL.

- [ ] **Step 3: Implement**

`bump.go`: `patternToRegexp` splits on `{{version}}`, `regexp.QuoteMeta`s the literal parts, and joins with `([0-9A-Za-z.+_-]+)`. `Bump` requires exactly one match, replaces the whole match with the rendered pattern, writes the file preserving mode. `Read` requires exactly one match and returns group 1.

`cli/version.go`: with no `set`, print each source's path and current value plus the latest tag (drift marked). With `set`, validate semver via `golang.org/x/mod/semver`, bump every source, and print the changed files. `--json` emits `{sources: [...], tag: "..."}`.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/version internal/cli
git commit -m "feat: version show/set with exactly-one-match bumping"
```

### Task 10: Archive and checksums

**Files:**
- Create: `internal/artifact/archive.go`, `internal/artifact/checksum.go`, `internal/artifact/artifact_test.go`

**Interfaces:**
- Produces: `artifact.Entry{Source, Name string}`, `artifact.Archive(dest, root string, entries []Entry) error`, `artifact.Checksums(paths []string) ([]byte, error)`.

- [ ] **Step 1: Write the failing tests**

```go
func TestArchiveLayout(t *testing.T) {
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "tq"), []byte("bin"), 0o755)
	os.WriteFile(filepath.Join(src, "tq.1"), []byte("man"), 0o644)
	dest := filepath.Join(t.TempDir(), "tquery_0.1.4_linux_amd64.tar.gz")
	err := Archive(dest, "tquery_0.1.4_linux_amd64", []Entry{
		{Source: filepath.Join(src, "tq"), Name: "tq"},
		{Source: filepath.Join(src, "tq.1"), Name: "man/tq.1"},
	})
	if err != nil { t.Fatal(err) }
	names := tarNames(t, dest)
	want := []string{"tquery_0.1.4_linux_amd64/", "tquery_0.1.4_linux_amd64/man/tq.1", "tquery_0.1.4_linux_amd64/tq"}
	if !reflect.DeepEqual(names, want) { t.Fatalf("names = %v", names) }
}

func TestArchiveRejectsEscapingNames(t *testing.T) {
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "x"), []byte("x"), 0o644)
	for _, name := range []string{"../x", "/abs/x"} {
		if err := Archive(filepath.Join(t.TempDir(), "a.tar.gz"), "root", []Entry{{Source: filepath.Join(src, "x"), Name: name}}); err == nil {
			t.Fatalf("want error for %q", name)
		}
	}
}

func TestChecksumsSorted(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "b"), []byte("b"), 0o644)
	os.WriteFile(filepath.Join(dir, "a"), []byte("a"), 0o644)
	out, err := Checksums([]string{filepath.Join(dir, "b"), filepath.Join(dir, "a")})
	if err != nil { t.Fatal(err) }
	if !strings.HasPrefix(string(out), "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb  a\n") {
		t.Fatalf("out = %q", out)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/artifact`
Expected: FAIL.

- [ ] **Step 3: Implement**

`Archive`: gzip+tar; root dir entry first; entries sorted by archive name; reject names that are absolute, contain `..` elements, or a backslash; preserve source mode (`0755` for executables, else `0644`). `Checksums`: sha256 each file, format `%x  %s\n` with basename, sorted by basename.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/artifact`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/artifact
git commit -m "feat: tarball packaging and sorted checksums"
```

### Task 11: Signing

**Files:**
- Create: `internal/sign/sign.go`, `internal/sign/sign_test.go`

**Interfaces:**
- Produces: `sign.Signer{Key, PublicKey string}`, `(Signer) Sign(ctx context.Context, file string) error`, `(Signer) Verify(ctx context.Context, file string) error`.

- [ ] **Step 1: Write the failing tests**

Stub `minisign` in a temp dir on `PATH` (script records `$@` to a file, writes `<file>.minisig`, exits 0), so the test needs no real key:

```go
func TestSignInvokesMinisign(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "minisign"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$MINISIGN_LOG\"\nfor last; do :; done\necho fake > \"$last.minisig\"\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv("MINISIGN_LOG", log)
	f := filepath.Join(t.TempDir(), "checksums.txt")
	os.WriteFile(f, []byte("x"), 0o644)

	s := Signer{Key: "/k/minisign.key", PublicKey: "/k/minisign.pub"}
	if err := s.Sign(context.Background(), f); err != nil { t.Fatal(err) }
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "-S") || !strings.Contains(string(b), f) { t.Fatalf("log = %q", b) }
}
```

Also `TestSignErrorPropagates` (stub exits 1) and `TestVerifyInvokesMinisignWithPublicKey`.

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/sign`
Expected: FAIL.

- [ ] **Step 3: Implement**

`Sign`: `exec.CommandContext(ctx, "minisign", "-S", "-s", s.Key, "-m", file)` with stdout/stderr connected to the command's error output; passphrase is handled by minisign itself (a passphrase-less key is required for unattended runs). `Verify`: `minisign -V -p s.PublicKey -m file -x file+".minisig"`. Errors wrap the command output. Never log the passphrase or environment.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/sign`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/sign
git commit -m "feat: minisign signing and verification"
```

### Task 12: Journal, pipeline runner and provider seam

**Files:**
- Create: `internal/pipeline/journal.go`, `internal/pipeline/pipeline.go`, `internal/pipeline/pipeline_test.go`, `internal/provider/provider.go`

**Interfaces:**
- Produces: `pipeline.Step{Name string; Run func(context.Context, *Context) error}`, `pipeline.Context{Project config.Project; Global config.Global; Tag, Version, WorkDir string; Targets []adapter.Target; Artifacts map[string][]adapter.Artifact; Assets []string; Notes string; Provider provider.Provider; DryRun bool; Journal *Journal; Log io.Writer}`, `pipeline.Runner{Steps []Step; Journal *Journal; Resume bool}`, `(Runner) Run(ctx context.Context, rc *Context) error`, `pipeline.Journal{Tag string; Steps map[string]StepState}`, `StepState{Status, Error, StartedAt, FinishedAt string}`, `LoadJournal(path string) (*Journal, error)`, `(Journal) Save(path string) error`, `JournalPath(project, tag string) string`; `provider.Provider` interface (`Name() string; AuthStatus(ctx) error; ReleaseExists(ctx, owner, repo, tag string) (bool, error); CreateRelease(ctx, Release) error; UploadAsset(ctx, owner, repo, tag, path string) error; ListAssets(ctx, owner, repo, tag string) ([]string, error); DownloadAsset(ctx, owner, repo, tag, name, destDir string) error`), `provider.Release{Owner, Repo, Tag, Title, Notes string; Draft bool}`, `provider.Register(name string, f func() Provider)`, `provider.New(name string) (Provider, error)`.

- [ ] **Step 1: Write the failing tests**

```go
func TestRunnerRecordsSteps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.json")
	j, _ := LoadJournal(path)
	var ran []string
	steps := []Step{
		{Name: "a", Run: func(context.Context, *Context) error { ran = append(ran, "a"); return nil }},
		{Name: "b", Run: func(context.Context, *Context) error { ran = append(ran, "b"); return nil }},
	}
	if err := (&Runner{Steps: steps, Journal: j}).Run(context.Background(), &Context{Tag: "v1", Journal: j}); err != nil { t.Fatal(err) }
	saved, _ := LoadJournal(path)
	if saved.Steps["a"].Status != "done" || saved.Steps["b"].Status != "done" { t.Fatalf("journal = %+v", saved.Steps) }
}

func TestRunnerStopsOnFailureAndResumes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.json")
	j, _ := LoadJournal(path)
	calls := 0
	fail := true
	steps := []Step{{Name: "build", Run: func(context.Context, *Context) error {
		calls++
		if fail { return errors.New("boom") }
		return nil
	}}}
	if err := (&Runner{Steps: steps, Journal: j}).Run(context.Background(), &Context{Tag: "v1", Journal: j}); err == nil { t.Fatal("want error") }
	fail = false
	j2, _ := LoadJournal(path)
	if err := (&Runner{Steps: steps, Journal: j2, Resume: true}).Run(context.Background(), &Context{Tag: "v1", Journal: j2}); err != nil { t.Fatal(err) }
	if calls != 2 { t.Fatalf("calls = %d", calls) }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/pipeline`
Expected: FAIL.

- [ ] **Step 3: Implement**

`Journal` is JSON at `JournalPath(project, tag)` = `StateDir()/project/tag.json`. `Runner.Run`: for each step, skip when `Resume` and status is `done`; mark `running` and save; run; on error set `failed` with the error text and save, then return `fmt.Errorf("%s: %w", step.Name, err)`; on success set `done` and save. Timestamps are RFC3339. `Context.Log` defaults to `io.Discard`.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/pipeline`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/pipeline
git commit -m "feat: journaled pipeline runner with resume"
```

### Task 13: Release steps, local provider, `release` command

**Files:**
- Create: `internal/provider/local.go`, `internal/pipeline/steps.go`, `internal/cli/release.go`, `internal/cli/release_test.go`

**Interfaces:**
- Consumes: Tasks 3, 4, 10, 11, 12.
- Produces: the `local` provider named `"local"` (registered via `provider.Register`), `pipeline.PreflightStep()`, `BumpStep()`, `BuildStep()`, `PackageStep()`, `SignStep()`, `TagStep()`, `PublishStep()`, `VerifyStep()`, `DefaultSteps() []Step`.

- [ ] **Step 1: Write the failing tests**

```go
func TestPreflightRefusesDirtyTree(t *testing.T) {
	repo := initRepo(t) // git init, commit a file, then modify it
	rc := &pipeline.Context{Project: config.Project{Path: repo, Name: "x"}, Tag: "v1.0.0"}
	err := pipeline.PreflightStep().Run(context.Background(), rc)
	if err == nil || !strings.Contains(err.Error(), "dirty") { t.Fatalf("err = %v", err) }
}

func TestPreflightRefusesExistingTag(t *testing.T) {
	repo := initRepo(t)
	run(t, repo, "git", "tag", "v1.0.0")
	rc := &pipeline.Context{Project: config.Project{Path: repo, Name: "x"}, Tag: "v1.0.0"}
	if err := pipeline.PreflightStep().Run(context.Background(), rc); err == nil { t.Fatal("want error") }
}

func TestPreflightRefusesDetachedHead(t *testing.T) {
	repo := initRepo(t)
	run(t, repo, "git", "checkout", "--detach")
	rc := &pipeline.Context{Project: config.Project{Path: repo, Name: "x"}, Tag: "v1.0.0"}
	if err := pipeline.PreflightStep().Run(context.Background(), rc); err == nil { t.Fatal("want error") }
}

type existingRelease struct{ provider.Provider }

func (existingRelease) ReleaseExists(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func TestPreflightRefusesExistingRelease(t *testing.T) {
	repo := initRepo(t)
	rc := &pipeline.Context{Project: config.Project{Path: repo, Name: "x"}, Tag: "v1.0.0", Provider: existingRelease{}}
	if err := pipeline.PreflightStep().Run(context.Background(), rc); err == nil { t.Fatal("want error") }
}

func TestDryRunDoesNotLeakBuildEnv(t *testing.T) {
	var log strings.Builder
	rc := &pipeline.Context{
		Project: config.Project{Name: "x", Build: config.ProjectBuild{Adapter: "go", Bins: []string{"x=."}, Env: []string{"TOKEN=s3cret"}}},
		Targets: []adapter.Target{{OS: "linux", Arch: "amd64"}},
		DryRun:  true, Log: &log,
	}
	if err := pipeline.BuildStep().Run(context.Background(), rc); err != nil { t.Fatal(err) }
	if strings.Contains(log.String(), "s3cret") { t.Fatalf("leaked env: %s", log.String()) }
}

func TestBumpStepEditsVersionFiles(t *testing.T) {
	repo := initRepo(t)
	os.WriteFile(filepath.Join(repo, "v.go"), []byte("const Version = \"0.1.0\"\n"), 0o644)
	rc := &pipeline.Context{Project: config.Project{Path: repo, Version: config.ProjectVersion{Files: []config.VersionFile{{Path: "v.go", Pattern: `const Version = "{{version}}"`}}}}, Version: "0.2.0"}
	if err := pipeline.BumpStep().Run(context.Background(), rc); err != nil { t.Fatal(err) }
	b, _ := os.ReadFile(filepath.Join(repo, "v.go"))
	if string(b) != "const Version = \"0.2.0\"\n" { t.Fatalf("got %q", b) }
}

func TestPackageStepUsesArchiveLayout(t *testing.T) {
	// build a Context with one artifact and one payload file, run PackageStep,
	// assert the tarball name is x_0.2.0_linux_amd64.tar.gz and contains root/x and root/man/x.1
}

func TestPackageStepPerBin(t *testing.T) {
	// same Context but Project.Build.Asset = "per-bin" with two artifacts,
	// assert assets are x_0.2.0_linux_amd64.tar.gz and y_0.2.0_linux_amd64.tar.gz
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/pipeline ./internal/cli -run 'Preflight|Bump|Package'`
Expected: FAIL.

- [ ] **Step 3: Implement**

`provider/local.go`: writes release assets to `dist/<tag>/`; `ReleaseExists` reports the directory; `ListAssets` lists it; `DownloadAsset` copies. Others return nil/`ErrNotSupported` where they make no sense.

`pipeline/steps.go`:
- **Preflight**: inside a git worktree; `git status --porcelain` empty; branch not detached (`git symbolic-ref --short HEAD`); tag does not exist (`git rev-parse -q --verify refs/tags/<tag>`); signing key exists; each target parses; provider release does not exist.
- **Bump**: for each version file call `version.Bump`; then `git add -A && git commit -m "chore(release): <tag>"` unless `--no-commit`.
- **Build**: one `BuildRequest` per target into `WorkDir/<target>`; call `adapter.Get(p.Build.Adapter)`; store artifacts on the context (`Artifacts map[string][]adapter.Artifact`).
- **Package**: per target, `artifact.Archive(WorkDir/<name>_<version>_<os>_<arch>.tar.gz, root, entries)` with binaries first and payload at repo-relative names; append to `Context.Assets`. When `Project.Build.Asset == "per-bin"`, emit one archive per binary named `<bin>_<version>_<os>_<arch>.tar.gz` and attach the payload only to the primary (first) binary.
- **Sign**: write `checksums.txt` via `artifact.Checksums(Assets)`, then `sign.Signer.Sign`; append both to `Assets`.
- **Tag**: `git tag -s <tag> -m <tag>` (falls back to `-a` with a warning when `git config user.signingkey` is unset); `git push origin <branch>`; `git push origin <tag>`.
- **Publish**: build notes (Task 14) or use `Context.Notes`; `provider.CreateRelease`; upload each asset.
- **Verify**: optional re-download check.

`cli/release.go`: parse the flags from the spec (`--bump`, `--tag`, `--targets`, `--draft`, `--dry-run`, `--yes`, `--notes-file`, `--resume`, `--publish-only`, `--no-commit`), resolve the project, compute the tag (`v` + semver), load the journal, and run `DefaultSteps()`. `--dry-run` prints each step name and the commands it would run (steps check `Context.DryRun` and print instead of executing).

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/provider internal/pipeline internal/cli
git commit -m "feat: release pipeline steps with local provider and dry-run"
```

### Task 14: GitHub provider, notes, publish

**Files:**
- Create: `internal/provider/github.go`, `internal/provider/github_test.go`, `internal/notes/notes.go`, `internal/notes/notes_test.go`

**Interfaces:**
- Consumes: `provider.Provider` (Task 13).
- Produces: `notes.Generate(dir, fromTag, toRef string) (string, error)`; GitHub provider named `"github"`.

- [ ] **Step 1: Write the failing tests**

```go
func TestNotesGroupsConventionalCommits(t *testing.T) {
	repo := initRepo(t)
	run(t, repo, "git", "tag", "v1.0.0")
	commit(t, repo, "feat: add table output")
	commit(t, repo, "fix: handle empty registry")
	commit(t, repo, "chore: tidy")
	got, err := Generate(repo, "v1.0.0", "HEAD")
	if err != nil { t.Fatal(err) }
	for _, want := range []string{"### Features", "- add table output", "### Fixes", "- handle empty registry"} {
		if !strings.Contains(got, want) { t.Fatalf("missing %q in:\n%s", want, got) }
	}
	if strings.Contains(got, "tidy") { t.Fatalf("chore leaked:\n%s", got) }
}

func TestGitHubProviderUsesGh(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "log")
	os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$GH_LOG\"\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("GH_LOG", log)
	p, _ := New("github")
	if err := p.CreateRelease(context.Background(), Release{Owner: "me", Repo: "x", Tag: "v1.0.0", Title: "v1.0.0", Notes: "notes"}); err != nil { t.Fatal(err) }
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "release create v1.0.0") || !strings.Contains(string(b), "--repo me/x") { t.Fatalf("log = %q", b) }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/notes ./internal/provider`
Expected: FAIL.

- [ ] **Step 3: Implement**

`notes.Generate`: `git log --pretty=format:%s <from>..<toRef>`; group by prefix (`feat` -> Features, `fix` -> Fixes, `perf` -> Performance, `refactor` -> Refactoring, `docs` -> Docs; others go under "Other" only when there are no grouped entries; `chore` is dropped). Output `## What changed\n\n### <Group>\n- <subject without prefix>\n`.

`github.go`: each method runs `gh` with `--repo <owner>/<repo>`:
- `AuthStatus`: `gh auth status` (exit code decides).
- `ReleaseExists`: `gh release view <tag>` - exit 1 means no release, other errors propagate.
- `CreateRelease`: `gh release create <tag> --title <title> --notes-file -` with notes on stdin, plus `--draft`.
- `UploadAsset`: `gh release upload <tag> <path>`.
- `ListAssets`: `gh release view <tag> --json assets -q '.assets[].name'`.
- `DownloadAsset`: `gh release download <tag> --pattern <name> --dir <destDir>`.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/provider internal/notes
git commit -m "feat: GitHub provider and conventional-commit notes"
```

### Task 15: Resume, publish-only, verify, log

**Files:**
- Modify: `internal/cli/release.go`, `internal/pipeline/steps.go`
- Create: `internal/cli/verify.go`, `internal/cli/log.go`, `internal/cli/resume_test.go`, `internal/history/history.go`, `internal/history/history_test.go`

**Interfaces:**
- Consumes: Tasks 12-14.
- Produces: working `--resume` and `--publish-only`; `ship verify [project] [--tag]`; `ship log [project] [-n]`; `history.Entry{Project, Tag string; Targets []string; At string}`, `history.Append(path string, e Entry) error`, `history.Read(path string, n int) ([]Entry, error)`.

- [ ] **Step 1: Write the failing tests**

```go
func TestPublishOnlySkipsBuild(t *testing.T) {
	var ran []string
	steps := []pipeline.Step{
		{Name: "build", Run: func(context.Context, *pipeline.Context) error { ran = append(ran, "build"); return nil }},
		{Name: "publish", Run: func(context.Context, *pipeline.Context) error { ran = append(ran, "publish"); return nil }},
	}
	got := pipeline.SelectSteps(steps, []string{"publish"})
	for _, s := range got {
		s.Run(context.Background(), &pipeline.Context{})
	}
	if strings.Join(ran, ",") != "publish" { t.Fatalf("ran = %v", ran) }
}

func TestHistoryAppendAndRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	history.Append(path, history.Entry{Project: "tquery", Tag: "v0.1.4"})
	entries, err := history.Read(path, 1)
	if err != nil || len(entries) != 1 || entries[0].Tag != "v0.1.4" { t.Fatalf("%v %v", entries, err) }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/cli -run 'PublishOnly|History'`
Expected: FAIL.

- [ ] **Step 3: Implement**

`pipeline.SelectSteps(steps []Step, names []string) []Step` (preserves order). `--publish-only` runs `["publish"]` (plus `verify` when requested), reusing the journal. `--resume` sets `Runner.Resume`. On a successful publish, append a JSON line `{"project","tag","targets","at"}` to `StateDir()/history.jsonl`; `ship log` prints the last N entries as a table or JSON. `ship verify`: resolve tag (latest tag from git when omitted), list assets from the provider, download into a temp dir, verify `checksums.txt.minisig` via `sign.Verify`, compare each asset's sha256 with the signed file, print `ok` or the mismatch.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/cli internal/pipeline
git commit -m "feat: resume, publish-only, verify and release log"
```

### Task 16: `doctor` and `init`

**Files:**
- Create: `internal/cli/doctor.go`, `internal/cli/init.go`, `internal/cli/doctor_test.go`

**Interfaces:**
- Consumes: Tasks 2-7.
- Produces: `ship doctor` and `ship init [--lang]`.

- [ ] **Step 1: Write the failing tests**

```go
func TestDoctorReportsMissingTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var out, errb bytes.Buffer
	if code := Run([]string{"doctor"}, &out, &errb); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(out.String(), "git") || !strings.Contains(out.String(), "missing") {
		t.Fatalf("out = %q", out.String())
	}
}

func TestInitWritesProjectConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n"), 0o644)
	old, _ := os.Getwd()
	defer os.Chdir(old)
	os.Chdir(dir)
	var out, errb bytes.Buffer
	if code := Run([]string{"init"}, &out, &errb); code != 0 { t.Fatalf("exit = %d: %s", code, errb.String()) }
	if _, err := os.Stat(filepath.Join(dir, "ship.toml")); err != nil { t.Fatal(err) }
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/cli -run 'Doctor|Init'`
Expected: FAIL.

- [ ] **Step 3: Implement**

`doctor.go`: check `git`, `gh`, `minisign`, `go`, `cargo` (optional - warn), signing key exists, `gh auth status`, every registry project exists and has a remote and a `ship.toml`; for each project print `ok`, `warn` or `missing`. Exit 1 when anything is missing, 0 otherwise. `--json` emits `[{"check","status","detail"}]`.

`init.go`: detect the adapter in cwd, write `ship.toml` with detected defaults when absent (refuse to overwrite), print the `[check]` list and next steps (`ship add .`).

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./... && go vet ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/cli
git commit -m "feat: doctor and init commands"
```