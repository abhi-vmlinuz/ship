package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
	"github.com/abhi-vmlinuz/ship/internal/doctor"
	"github.com/abhi-vmlinuz/ship/internal/history"
	"github.com/abhi-vmlinuz/ship/internal/notes"
	"github.com/abhi-vmlinuz/ship/internal/onboard"
	"github.com/abhi-vmlinuz/ship/internal/pipeline"
	"github.com/abhi-vmlinuz/ship/internal/project"
	"github.com/abhi-vmlinuz/ship/internal/release"
	"github.com/abhi-vmlinuz/ship/internal/ui"
	upd "github.com/abhi-vmlinuz/ship/internal/update"
	"github.com/abhi-vmlinuz/ship/internal/version"
)

// tool is one MCP tool: a JSON schema for the model and a handler.
type tool struct {
	name        string
	description string
	schema      map[string]any
	run         func(context.Context, json.RawMessage) (string, error)
	readOnly    bool
	destructive bool
}

var toolRegistry = []tool{
	{
		name:        "ship_list_projects",
		description: "List the projects registered with ship, with their forge, latest semver tag, git tree state and path. Read-only.",
		schema:      objectSchema(nil),
		readOnly:    true,
		run:         runListProjects,
	},
	{
		name:        "ship_project_status",
		description: "Show one project's detail: path, git branch and head, tree state, latest tag, adapter targets, asset mode, prerelease channel, workspace components and version sources. project is a registered name or a path and defaults to the current directory. Read-only.",
		schema: objectSchema(map[string]any{
			"project": strProp("registered project name or path; defaults to the current directory"),
		}),
		readOnly: true,
		run:      runProjectStatus,
	},
	{
		name:        "ship_doctor",
		description: "Check the environment: required tools (git, minisign, gh or glab for the forges in use), signing key, forge auth and every registered project. Read-only.",
		schema:      objectSchema(nil),
		readOnly:    true,
		run:         runDoctor,
	},
	{
		name:        "ship_version",
		description: "Show the latest tag and the version values found in the project's configured version files. With set, rewrites every configured version file in place - this mutates the working tree.",
		schema: objectSchema(map[string]any{
			"project": strProp("registered project name or path; defaults to the current directory"),
			"set":     strProp("semver version to write into every configured version file (mutates files)"),
			"json":    boolProp("return JSON instead of text"),
		}),
		run: runVersion,
	},
	{
		name:        "ship_release",
		description: "Run the release pipeline for a project: bump version files, build every component, package, sign, tag and publish. Defaults to a dry run that prints what would happen; a real release only happens with dry_run=false and confirm=true. bump is patch (default), minor or major, and tag overrides bump. A prerelease channel configured in ship.toml is kept (beta -> beta.1 -> beta.2); pre overrides it and stable graduates to a final tag, and prerelease tags are marked as prereleases on the forge (GitLab has no draft/prerelease flags, so those options are no-ops there). targets is a comma-separated os/arch list, formats overrides package formats, and notes_file uses notes from a file when creating the release. retag moves an existing tag to HEAD, force-pushes it and overwrites the existing release assets; with notes_file it also replaces the existing release description. publish_only retries the upload from the journal, resume continues a failed run, no_commit leaves the version bump uncommitted.",
		schema: objectSchema(map[string]any{
			"project":      strProp("registered project name or path; defaults to the current directory"),
			"tag":          strProp("explicit tag, overriding bump"),
			"bump":         map[string]any{"type": "string", "enum": []string{"patch", "minor", "major"}, "description": "semver component to bump (default patch)"},
			"targets":      strProp("comma-separated os/arch targets, overriding project and global config"),
			"formats":      strProp("comma-separated package formats (deb,rpm,xbps), overriding project [package].formats"),
			"notes_file":   strProp("release notes file used when creating the release"),
			"pre":          strProp("prerelease identifier for the next tag, e.g. beta (overrides ship.toml)"),
			"stable":       boolProp("cut a final tag even if ship.toml sets prerelease"),
			"dry_run":      boolProp("run the pipeline without changing anything; defaults to true, and a real release also requires confirm=true"),
			"draft":        boolProp("create a draft release"),
			"retag":        boolProp("move an existing tag to HEAD, force-push it and overwrite the existing release assets"),
			"resume":       boolProp("resume from the release journal"),
			"publish_only": boolProp("only upload the release for the journal's tag"),
			"no_commit":    boolProp("do not commit the version bump"),
			"confirm":      boolProp("must be true, together with dry_run=false, to perform a real release"),
		}),
		destructive: true,
		run:         runRelease,
	},
	{
		name:        "ship_verify",
		description: "Verify a published release: download its assets, check the minisign signature over checksums.txt with the in-process verifier, validate every checksum entry and reject unlisted assets. project defaults to the current directory; tag defaults to the latest semver tag.",
		schema: objectSchema(map[string]any{
			"project": strProp("registered project name or path; defaults to the current directory"),
			"tag":     strProp("tag to verify; defaults to the latest semver tag"),
		}),
		readOnly: true,
		run:      runVerify,
	},
}

func lookupTool(name string) (tool, bool) {
	for _, tl := range toolRegistry {
		if tl.name == name {
			return tl, true
		}
	}
	return tool{}, false
}

// toolDefs renders the registry for tools/list.
func toolDefs() []map[string]any {
	defs := make([]map[string]any, 0, len(toolRegistry))
	for _, tl := range toolRegistry {
		defs = append(defs, map[string]any{
			"name":        tl.name,
			"description": tl.description,
			"inputSchema": tl.schema,
			"annotations": map[string]any{
				"readOnlyHint": tl.readOnly, "destructiveHint": tl.destructive,
				"idempotentHint": tl.readOnly, "openWorldHint": false,
			},
		})
	}
	return defs
}

func objectSchema(props map[string]any) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	return map[string]any{"type": "object", "properties": props}
}

func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func decodeArgs(raw json.RawMessage, out any) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

// withLog keeps a failure readable by appending whatever the engine logged
// before it gave up.
func withLog(err error, log *bytes.Buffer) error {
	if lg := strings.TrimSpace(log.String()); lg != "" {
		return fmt.Errorf("%v\n%s", err, lg)
	}
	return err
}

func runListProjects(context.Context, json.RawMessage) (string, error) {
	paths, err := config.LoadRegistry()
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "no projects registered; add one with: ship add <path>", nil
	}
	rows := make([][]string, 0, len(paths))
	for _, path := range paths {
		name, forge, latest, tree := "", "?", "-", "clean"
		if p, err := config.LoadProject(path); err == nil {
			name, forge = p.Name, p.Forge
		}
		if st, err := detect.Repo(path); err == nil {
			if forge == "" || forge == "?" {
				forge = st.Forge
			}
			latest = release.LatestTag(st.Tags)
			if st.Dirty {
				tree = "dirty"
			}
			if name == "" {
				name = st.Name
			}
		}
		if name == "" {
			name = filepath.Base(path)
		}
		rows = append(rows, []string{name, forge, latest, tree, path})
	}
	var b strings.Builder
	ui.Table(&b, []string{"NAME", "FORGE", "LATEST", "TREE", "PATH"}, rows)
	return b.String(), nil
}

type versionSource struct {
	Path    string `json:"path"`
	Pattern string `json:"pattern"`
	Section string `json:"section,omitempty"`
	Value   string `json:"value"`
}

type versionOut struct {
	Tag     string          `json:"tag"`
	Sources []versionSource `json:"sources"`
}

func runProjectStatus(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Project string `json:"project"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	dir, err := resolveProject(a.Project)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(dir); err != nil {
		return "", fmt.Errorf("project %q: %w", a.Project, err)
	}
	name, forge, owner, repoName := "", "?", "", ""
	branch, head, latest, adapterName := "", "", "-", ""
	asset, prerelease := "", ""
	dirty := false
	var targets, bins []string
	var components []config.Component
	var sources []versionSource
	if p, err := config.LoadProject(dir); err == nil {
		name, forge, owner, repoName = p.Name, p.Forge, p.Owner, p.Repo
		adapterName, asset, prerelease = p.Build.Adapter, p.Build.Asset, p.Prerelease
		targets, bins, components = p.Build.Targets, p.Build.Bins, p.Components
		for _, vf := range p.Version.Files {
			value := "?"
			if v, err := version.ReadIn(filepath.Join(dir, vf.Path), vf.Section, vf.Pattern); err == nil {
				value = v
			}
			sources = append(sources, versionSource{Path: vf.Path, Pattern: vf.Pattern, Section: vf.Section, Value: value})
		}
	}
	if st, err := detect.Repo(dir); err == nil {
		if forge == "" || forge == "?" {
			forge = st.Forge
		}
		if owner == "" {
			owner = st.Owner
		}
		if repoName == "" {
			repoName = st.Name
		}
		branch, head, dirty = st.Branch, st.Head, st.Dirty
		latest = release.LatestTag(st.Tags)
		if name == "" {
			name = st.Name
		}
	}
	if name == "" {
		name = filepath.Base(dir)
	}
	tree := "clean"
	if dirty {
		tree = "dirty"
	}
	var b strings.Builder
	if repoName != "" {
		fmt.Fprintf(&b, "%s (%s/%s/%s)\n", name, forge, owner, repoName)
	} else {
		fmt.Fprintf(&b, "%s\n", name)
	}
	fmt.Fprintf(&b, "  path:     %s\n", dir)
	fmt.Fprintf(&b, "  branch:   %s @ %s\n", branch, head)
	fmt.Fprintf(&b, "  latest:   %s\n", latest)
	fmt.Fprintf(&b, "  tree:     %s\n", tree)
	fmt.Fprintf(&b, "  adapter:  %s %v\n", adapterName, targets)
	if asset != "" {
		fmt.Fprintf(&b, "  asset:    %s\n", asset)
	}
	if prerelease != "" {
		fmt.Fprintf(&b, "  channel:  prerelease %s\n", prerelease)
	}
	if len(bins) > 0 {
		fmt.Fprintf(&b, "  bins:     %v\n", bins)
	}
	for _, c := range components {
		line := fmt.Sprintf("  component: %s (%s, %s)", c.Name, c.Path, c.Adapter)
		if len(c.Bins) > 0 {
			line += " bins " + strings.Join(c.Bins, ",")
		}
		fmt.Fprintln(&b, line)
	}
	for _, src := range sources {
		pat := src.Pattern
		if src.Section != "" {
			pat = "[" + src.Section + "] " + pat
		}
		fmt.Fprintf(&b, "  version:  %s = %s (%s)\n", src.Path, src.Value, pat)
	}
	return b.String(), nil
}

func runDoctor(context.Context, json.RawMessage) (string, error) {
	var b strings.Builder
	for _, c := range doctor.Checks() {
		fmt.Fprintf(&b, "%-7s %-30s %s\n", c.Status, c.Check, strings.TrimSpace(c.Detail))
	}
	return b.String(), nil
}

func runVersion(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Project string `json:"project"`
		Set     string `json:"set"`
		JSON    bool   `json:"json"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	dir, err := resolveProject(a.Project)
	if err != nil {
		return "", err
	}
	p, err := config.LoadProject(dir)
	if err != nil {
		return "", err
	}
	out := versionOut{Tag: "-"}
	if repo, err := detect.Repo(dir); err == nil {
		out.Tag = release.LatestTag(repo.Tags)
	}
	if a.Set != "" {
		v := strings.TrimPrefix(a.Set, "v")
		if !semver.IsValid("v" + v) {
			return "", fmt.Errorf("%q is not a valid semver version", a.Set)
		}
		for _, vf := range p.Version.Files {
			if err := version.BumpIn(filepath.Join(dir, vf.Path), vf.Section, vf.Pattern, v); err != nil {
				return "", err
			}
			out.Sources = append(out.Sources, versionSource{Path: vf.Path, Pattern: vf.Pattern, Section: vf.Section, Value: v})
		}
	} else {
		for _, vf := range p.Version.Files {
			value := "?"
			if v, err := version.ReadIn(filepath.Join(dir, vf.Path), vf.Section, vf.Pattern); err == nil {
				value = v
			}
			out.Sources = append(out.Sources, versionSource{Path: vf.Path, Pattern: vf.Pattern, Section: vf.Section, Value: value})
		}
	}
	if a.JSON {
		b, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return "", err
		}
		return string(b) + "\n", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "latest tag: %s\n", out.Tag)
	for _, src := range out.Sources {
		pat := src.Pattern
		if src.Section != "" {
			pat = "[" + src.Section + "] " + pat
		}
		fmt.Fprintf(&b, "  %s = %s (%s)\n", src.Path, src.Value, pat)
	}
	return b.String(), nil
}

type releaseArgs struct {
	Project     string `json:"project"`
	Tag         string `json:"tag"`
	Bump        string `json:"bump"`
	Targets     string `json:"targets"`
	Formats     string `json:"formats"`
	NotesFile   string `json:"notes_file"`
	Pre         string `json:"pre"`
	Stable      bool   `json:"stable"`
	DryRun      *bool  `json:"dry_run"`
	Draft       bool   `json:"draft"`
	Retag       bool   `json:"retag"`
	Resume      bool   `json:"resume"`
	PublishOnly bool   `json:"publish_only"`
	NoCommit    bool   `json:"no_commit"`
	Confirm     bool   `json:"confirm"`
}

// effectiveDryRun enforces the safety rule: a real release needs both an
// explicit dry_run=false and confirm=true. Everything else is a dry run.
func (a releaseArgs) effectiveDryRun() (dry bool, note string) {
	if a.DryRun != nil && !*a.DryRun && a.Confirm {
		return false, ""
	}
	if a.DryRun != nil && !*a.DryRun {
		return true, "confirm is required for a real release; running a dry run instead"
	}
	return true, ""
}

func runRelease(ctx context.Context, raw json.RawMessage) (string, error) {
	var a releaseArgs
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	dir, err := resolveProject(a.Project)
	if err != nil {
		return "", err
	}
	dry, note := a.effectiveDryRun()
	var log bytes.Buffer
	opts := release.Options{
		Dir: dir, Tag: a.Tag, Bump: a.Bump, Targets: a.Targets, Formats: splitCSV(a.Formats), Pre: a.Pre, Stable: a.Stable,
		Draft: a.Draft, Retag: a.Retag, DryRun: dry, Resume: a.Resume, PublishOnly: a.PublishOnly, NoCommit: a.NoCommit,
		NotesFile: a.NotesFile, Log: &log,
	}
	if !dry {
		opts.Confirm = func(string) bool { return true }
	}
	res, err := release.Run(ctx, opts)
	if err != nil {
		return "", withLog(err, &log)
	}
	var b strings.Builder
	if note != "" {
		b.WriteString(note + "\n")
	}
	if res.DryRun {
		fmt.Fprintf(&b, "dry run: %s %s (nothing changed)\n", res.Project, res.Tag)
	} else {
		fmt.Fprintf(&b, "released %s %s\n", res.Project, res.Tag)
	}
	b.WriteString(log.String())
	return b.String(), nil
}

func runVerify(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Project string `json:"project"`
		Tag     string `json:"tag"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	dir, err := resolveProject(a.Project)
	if err != nil {
		return "", err
	}
	var log bytes.Buffer
	summary, err := release.Verify(ctx, release.VerifyOptions{Dir: dir, Tag: a.Tag, Log: &log})
	if err != nil {
		return "", withLog(err, &log)
	}
	if lg := strings.TrimSpace(log.String()); lg != "" {
		return summary + "\n" + lg, nil
	}
	return summary, nil
}

func init() {
	toolRegistry = append(toolRegistry, extendedTools...)
}

// extendedTools cover the rest of ship's operations: onboarding, journals,
// notes preview, history and global configuration.
var extendedTools = []tool{
	{
		name:        "ship_add_project",
		description: "Detect a repository and register it with ship, writing or merging its ship.toml. Mixed-language repos without a root manifest are detected as [[components]]. path defaults to the current directory. Mutates the registry and may write ship.toml.",
		schema: objectSchema(map[string]any{
			"path":  strProp("repository path; defaults to the current directory"),
			"name":  strProp("project name override"),
			"forge": strProp("forge override, e.g. github or gitlab"),
		}),
		run: runAddProject,
	},
	{
		name:        "ship_init_project",
		description: "Write ship.toml for a repository without registering it. Mixed-language repos are auto-detected as [[components]]; lang forces a single adapter and formats seeds [package].formats. Mutates the working tree.",
		schema: objectSchema(map[string]any{
			"path":    strProp("repository path; defaults to the current directory"),
			"lang":    strProp("force an adapter: go, rust, node, python, shell or generic"),
			"formats": strProp("comma-separated package formats to seed beside tar.gz (deb,rpm,xbps)"),
		}),
		run: runInitProject,
	},
	{
		name:        "ship_release_log",
		description: "Recent successful releases recorded on this machine. Read-only.",
		schema: objectSchema(map[string]any{
			"limit": intProp("maximum entries, newest last; default 10"),
			"json":  boolProp("return JSON instead of text"),
		}),
		run: releaseLog,
	},
	{
		name:        "ship_journal",
		description: "Read the newest release journal of a project: per-step status with errors, and the assets it produced. Read-only.",
		schema: objectSchema(map[string]any{
			"project": strProp("registered project name or path; defaults to the current directory"),
		}),
		run: journalTool,
	},
	{
		name:        "ship_notes",
		description: "Preview the release notes the next release would publish, grouped from conventional commits since the latest tag. Read-only.",
		schema: objectSchema(map[string]any{
			"project": strProp("registered project name or path; defaults to the current directory"),
		}),
		run: notesTool,
	},
	{
		name:        "ship_update_status",
		description: "Show ship's update preferences (automatic checks, interval, channel) and the cached result of the last release check. Read-only and offline.",
		schema:      objectSchema(nil),
		readOnly:    true,
		run:         runUpdateStatus,
	},
	{
		name:        "ship_update",
		description: "Check for a newer ship release or install it. action=check (default) is read-only; action=install verifies the release signature and checksums, health-checks the new binary and atomically replaces the current one, but only with confirm=true. action=rollback restores the previous binary. Package-managed installs are refused.",
		schema: objectSchema(map[string]any{
			"action":  map[string]any{"type": "string", "enum": []string{"check", "install", "rollback"}, "description": "check (default), install or rollback"},
			"channel": strProp("stable or beta, overriding the configured channel"),
			"confirm": boolProp("must be true for install; without it the tool only checks"),
		}),
		destructive: true,
		run:         runUpdate,
	},
	{
		name:        "ship_attach",
		description: "Add package formats to an existing release (built from the published tarballs), regenerate and re-sign checksums, and optionally replace the release description from notes_file. Defaults to a dry run; a real attach requires dry_run=false and confirm=true. With notes_file and no new package formats it only edits the release notes.",
		schema: objectSchema(map[string]any{
			"project":    strProp("registered project name or path; defaults to the current directory"),
			"tag":        strProp("existing release tag; defaults to the latest journal tag"),
			"formats":    strProp("comma-separated package formats to add (deb,rpm,xbps); defaults to project [package].formats"),
			"notes_file": strProp("optional path to a release notes file; replaces the existing release description"),
			"dry_run":    boolProp("run without changing anything; defaults to true"),
			"confirm":    boolProp("must be true, together with dry_run=false, to perform a real attach"),
		}),
		destructive: true,
		run:         runAttach,
	},
	{
		name:        "ship_config",
		description: "Read or change the global ship configuration (targets, concurrency, signing key, public key). action=get returns it; action=set needs key and value and rewrites ~/.config/ship/config.toml.",
		schema: objectSchema(map[string]any{
			"action": map[string]any{"type": "string", "enum": []string{"get", "set"}, "description": "get or set"},
			"key":    strProp("targets, concurrency, sign.key, sign.public_key, update.auto_check, update.check_interval or update.channel"),
			"value":  strProp("new value when setting"),
		}),
		run: configTool,
	},
	{
		name:        "ship_onboard",
		description: "Inspect or run one-time machine onboarding: create a passwordless Ed25519 minisign key pair and write the global ship config. action=status (default) is read-only. action=run is idempotent and refuses to overwrite existing keys or partially configured signing settings; once onboarded from any surface (CLI, TUI, MCP), later runs are no-ops.",
		schema: objectSchema(map[string]any{
			"action": map[string]any{"type": "string", "enum": []string{"status", "run"}, "description": "status (default) or run"},
		}),
		run: runOnboard,
	},
}

func runAddProject(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Path  string `json:"path"`
		Name  string `json:"name"`
		Forge string `json:"forge"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	dir := a.Path
	if dir == "" {
		dir, _ = os.Getwd()
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	p, checks, err := project.Add(abs, a.Name, a.Forge)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "added %s (%s/%s/%s)\n", p.Name, p.Forge, p.Owner, p.Repo)
	fmt.Fprintf(&b, "adapter: %s\ntargets: %s\n", p.Build.Adapter, strings.Join(p.Build.Targets, ","))
	if len(p.Build.Bins) > 0 {
		fmt.Fprintf(&b, "bins: %s\n", strings.Join(p.Build.Bins, ","))
	}
	if p.Prerelease != "" {
		fmt.Fprintf(&b, "prerelease: %s\n", p.Prerelease)
	}
	for _, c := range p.Components {
		fmt.Fprintf(&b, "component: %s (%s, %s)\n", c.Name, c.Path, c.Adapter)
	}
	for _, c := range checks {
		fmt.Fprintf(&b, "[check] %s\n", c)
	}
	return b.String(), nil
}

func runInitProject(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Path    string `json:"path"`
		Lang    string `json:"lang"`
		Formats string `json:"formats"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	dir := a.Path
	if dir == "" {
		dir, _ = os.Getwd()
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	p, checks, err := project.Init(project.InitOptions{Dir: abs, Lang: a.Lang, Formats: splitCSV(a.Formats)})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "wrote %s\n", filepath.Join(abs, "ship.toml"))
	fmt.Fprintf(&b, "adapter: %s\n", p.Build.Adapter)
	for _, c := range p.Components {
		fmt.Fprintf(&b, "component: %s (%s, %s)\n", c.Name, c.Path, c.Adapter)
	}
	for _, c := range checks {
		fmt.Fprintf(&b, "[check] %s\n", c)
	}
	return b.String(), nil
}

func releaseLog(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Limit int  `json:"limit"`
		JSON  bool `json:"json"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	if a.Limit <= 0 {
		a.Limit = 10
	}
	entries, err := history.Read(filepath.Join(config.StateDir(), "history.jsonl"), a.Limit)
	if err != nil {
		return "", err
	}
	if a.JSON {
		b, err := json.Marshal(entries)
		return string(b), err
	}
	if len(entries) == 0 {
		return "no releases recorded", nil
	}
	var b strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&b, "%s  %-12s %s\n", e.At, e.Project, e.Tag)
	}
	return b.String(), nil
}

// projectArg decodes {"project": ...} and resolves it to a directory.
func projectArg(raw json.RawMessage) (string, error) {
	var a struct {
		Project string `json:"project"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	return resolveProject(a.Project)
}

func journalTool(_ context.Context, raw json.RawMessage) (string, error) {
	dir, err := projectArg(raw)
	if err != nil {
		return "", err
	}
	p, err := config.LoadProject(dir)
	if err != nil {
		return "", err
	}
	tag, path := pipeline.LatestJournal(p.Name)
	if path == "" {
		return "", fmt.Errorf("no release journal for %s", p.Name)
	}
	j, err := pipeline.LoadJournal(path)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", p.Name, tag)
	names := make([]string, 0, len(j.Steps))
	for n := range j.Steps {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		st := j.Steps[n]
		line := fmt.Sprintf("%-9s %-9s %s", st.Status, n, st.Error)
		fmt.Fprintln(&b, strings.TrimRight(line, " "))
	}
	if len(j.Assets) > 0 {
		b.WriteString("assets:\n")
		for _, a := range j.Assets {
			fmt.Fprintf(&b, "  %s\n", filepath.Base(a))
		}
	}
	return b.String(), nil
}

func notesTool(_ context.Context, raw json.RawMessage) (string, error) {
	dir, err := projectArg(raw)
	if err != nil {
		return "", err
	}
	latest := ""
	if repo, err := detect.Repo(dir); err == nil && len(repo.Tags) > 0 {
		latest = release.LatestTag(repo.Tags)
	}
	return notes.Generate(dir, latest, "HEAD")
}

func configTool(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Action string `json:"action"`
		Key    string `json:"key"`
		Value  string `json:"value"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	g, err := config.LoadGlobal()
	if err != nil {
		return "", err
	}
	if a.Action == "" || a.Action == "get" {
		b, err := json.MarshalIndent(g, "", "  ")
		return string(b), err
	}
	if a.Action != "set" {
		return "", fmt.Errorf("unknown action %q", a.Action)
	}
	switch a.Key {
	case "targets":
		g.Build.Targets = splitCSV(a.Value)
	case "concurrency":
		n, err := strconv.Atoi(a.Value)
		if err != nil || n < 1 {
			return "", fmt.Errorf("concurrency must be a positive number")
		}
		g.Build.Concurrency = n
	case "sign.key":
		g.Sign.Key = a.Value
	case "sign.public_key":
		g.Sign.PublicKey = a.Value
	case "update.auto_check":
		switch strings.ToLower(strings.TrimSpace(a.Value)) {
		case "true", "on", "1", "yes":
			g.Update.AutoCheck = true
		case "false", "off", "0", "no":
			g.Update.AutoCheck = false
		default:
			return "", fmt.Errorf("update.auto_check must be true or false")
		}
	case "update.check_interval":
		iv, err := upd.NormalizeInterval(a.Value)
		if err != nil {
			return "", err
		}
		g.Update.CheckInterval = iv
	case "update.channel":
		ch, err := upd.NormalizeChannel(a.Value)
		if err != nil {
			return "", err
		}
		g.Update.Channel = ch
	default:
		return "", fmt.Errorf("unknown config key %q", a.Key)
	}
	if err := config.SaveGlobal(g); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s = %s", a.Key, a.Value), nil
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func intProp(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func updateClient() (*upd.Client, error) {
	g, err := config.LoadGlobal()
	if err != nil {
		return nil, err
	}
	if !semver.IsValid("v"+strings.TrimPrefix(Version, "v")) || Version == "dev" {
		return nil, fmt.Errorf("this build has no release version (%q), so it cannot check for updates", Version)
	}
	return upd.ShipClient(g, Version), nil
}

func runUpdateStatus(_ context.Context, _ json.RawMessage) (string, error) {
	g, err := config.LoadGlobal()
	if err != nil {
		return "", err
	}
	res, err := upd.LoadResult()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "current:          %s\n", Version)
	fmt.Fprintf(&b, "auto_check:       %v\n", g.Update.AutoCheck)
	fmt.Fprintf(&b, "check_interval:   %s\n", g.Update.CheckInterval)
	fmt.Fprintf(&b, "channel:          %s\n", g.Update.Channel)
	fmt.Fprintf(&b, "last check:       %s\n", upd.Summary(res))
	if res.CheckedAt != "" {
		fmt.Fprintf(&b, "checked_at:       %s\n", res.CheckedAt)
	}
	return b.String(), nil
}

func runUpdate(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Action  string `json:"action"`
		Channel string `json:"channel"`
		Confirm bool   `json:"confirm"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	client, err := updateClient()
	if err != nil {
		return "", err
	}
	if a.Channel != "" {
		ch, err := upd.NormalizeChannel(a.Channel)
		if err != nil {
			return "", err
		}
		client.Channel = ch
	}
	switch a.Action {
	case "", "check":
		res, err := client.RunCheck(ctx)
		if err != nil {
			return upd.Summary(res), err
		}
		return upd.Summary(res), nil
	case "install":
		if !a.Confirm {
			return "", fmt.Errorf("install requires confirm=true; nothing was changed")
		}
		res, err := client.Install(ctx)
		if err != nil {
			return "", err
		}
		return res.Message, nil
	case "rollback":
		res, err := client.Rollback(ctx)
		if err != nil {
			return "", err
		}
		return res.Message, nil
	default:
		return "", fmt.Errorf("unknown update action %q (check, install or rollback)", a.Action)
	}
}

func runOnboard(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Action string `json:"action"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	if a.Action == "" || a.Action == "status" {
		st, err := onboard.Inspect()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("done: %v\ndetail: %s\nconfig: %s\nkey: %s\npublic key file: %s\npublic key: %s\n",
			st.Done, st.Detail, st.ConfigPath, st.KeyPath, st.PublicKeyPath, st.PublicKey), nil
	}
	if a.Action != "run" {
		return "", fmt.Errorf("unknown onboarding action %q (status or run)", a.Action)
	}
	res, err := onboard.Run(ctx)
	if err != nil {
		return "", err
	}
	return res.Message, nil
}

func runAttach(ctx context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Project   string `json:"project"`
		Tag       string `json:"tag"`
		Formats   string `json:"formats"`
		NotesFile string `json:"notes_file"`
		DryRun    *bool  `json:"dry_run"`
		Confirm   bool   `json:"confirm"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return "", err
	}
	dir, err := resolveProject(a.Project)
	if err != nil {
		return "", err
	}
	dry := true
	note := ""
	if a.DryRun != nil && !*a.DryRun {
		if a.Confirm {
			dry = false
		} else {
			note = "confirm is required for a real attach; running a dry run instead"
		}
	}
	var log bytes.Buffer
	opts := release.AttachOptions{
		Dir:       dir,
		Tag:       a.Tag,
		Formats:   splitCSV(a.Formats),
		NotesFile: a.NotesFile,
		DryRun:    dry,
		Log:       &log,
	}
	if !dry {
		opts.Confirm = func(string) bool { return true }
	}
	tag, err := release.Attach(ctx, opts)
	if err != nil {
		return "", withLog(err, &log)
	}
	var b strings.Builder
	if note != "" {
		b.WriteString(note + "\n")
	}
	if dry {
		fmt.Fprintf(&b, "dry run: attach to %s (nothing changed)\n", tag)
	} else {
		fmt.Fprintf(&b, "attached to %s\n", tag)
	}
	b.WriteString(log.String())
	return b.String(), nil
}
