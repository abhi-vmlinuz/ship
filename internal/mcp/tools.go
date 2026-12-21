package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
	"github.com/abhi-vmlinuz/ship/internal/doctor"
	"github.com/abhi-vmlinuz/ship/internal/release"
	"github.com/abhi-vmlinuz/ship/internal/ui"
	"github.com/abhi-vmlinuz/ship/internal/version"
)

// tool is one MCP tool: a JSON schema for the model and a handler.
type tool struct {
	name        string
	description string
	schema      map[string]any
	run         func(context.Context, json.RawMessage) (string, error)
}

var toolRegistry = []tool{
	{
		name:        "ship_list_projects",
		description: "List the projects registered with ship, with their forge, latest semver tag, git tree state and path. Read-only.",
		schema:      objectSchema(nil),
		run:         runListProjects,
	},
	{
		name:        "ship_project_status",
		description: "Show one project's detail: path, git branch and head, tree state, latest tag, adapter targets and version sources. project is a registered name or a path and defaults to the current directory. Read-only.",
		schema: objectSchema(map[string]any{
			"project": strProp("registered project name or path; defaults to the current directory"),
		}),
		run: runProjectStatus,
	},
	{
		name:        "ship_doctor",
		description: "Check the environment: required tools (git, gh, minisign), signing key, gh auth and every registered project. Read-only.",
		schema:      objectSchema(nil),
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
		description: "Run the release pipeline for a project: bump version files, build, package, sign, tag and publish. Defaults to a dry run that prints what would happen; a real release only happens with dry_run=false and confirm=true. bump is patch (default), minor or major, and tag overrides bump. targets is a comma-separated os/arch list. publish_only retries the upload from the journal, resume continues a failed run, no_commit leaves the version bump uncommitted.",
		schema: objectSchema(map[string]any{
			"project":      strProp("registered project name or path; defaults to the current directory"),
			"tag":          strProp("explicit tag, overriding bump"),
			"bump":         map[string]any{"type": "string", "enum": []string{"patch", "minor", "major"}, "description": "semver component to bump (default patch)"},
			"targets":      strProp("comma-separated os/arch targets, overriding project and global config"),
			"dry_run":      boolProp("run the pipeline without changing anything; defaults to true, and a real release also requires confirm=true"),
			"draft":        boolProp("create a draft release"),
			"resume":       boolProp("resume from the release journal"),
			"publish_only": boolProp("only upload the release for the journal's tag"),
			"no_commit":    boolProp("do not commit the version bump"),
			"confirm":      boolProp("must be true, together with dry_run=false, to perform a real release"),
		}),
		run: runRelease,
	},
	{
		name:        "ship_verify",
		description: "Verify a published release: download its assets, check the minisign signature over checksums.txt and every checksum. project defaults to the current directory; tag defaults to the latest semver tag.",
		schema: objectSchema(map[string]any{
			"project": strProp("registered project name or path; defaults to the current directory"),
			"tag":     strProp("tag to verify; defaults to the latest semver tag"),
		}),
		run: runVerify,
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
			forge, latest = st.Forge, release.LatestTag(st.Tags)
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
	dirty := false
	var targets, bins []string
	var sources []versionSource
	if p, err := config.LoadProject(dir); err == nil {
		name, forge, owner, repoName = p.Name, p.Forge, p.Owner, p.Repo
		adapterName, targets, bins = p.Build.Adapter, p.Build.Targets, p.Build.Bins
		for _, vf := range p.Version.Files {
			value := "?"
			if v, err := version.ReadIn(filepath.Join(dir, vf.Path), vf.Section, vf.Pattern); err == nil {
				value = v
			}
			sources = append(sources, versionSource{Path: vf.Path, Pattern: vf.Pattern, Value: value})
		}
	}
	if st, err := detect.Repo(dir); err == nil {
		forge, owner, repoName = st.Forge, st.Owner, st.Name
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
	if len(bins) > 0 {
		fmt.Fprintf(&b, "  bins:     %v\n", bins)
	}
	for _, src := range sources {
		fmt.Fprintf(&b, "  version:  %s = %s (%s)\n", src.Path, src.Value, src.Pattern)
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
			out.Sources = append(out.Sources, versionSource{Path: vf.Path, Pattern: vf.Pattern, Value: v})
		}
	} else {
		for _, vf := range p.Version.Files {
			value := "?"
			if v, err := version.ReadIn(filepath.Join(dir, vf.Path), vf.Section, vf.Pattern); err == nil {
				value = v
			}
			out.Sources = append(out.Sources, versionSource{Path: vf.Path, Pattern: vf.Pattern, Value: value})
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
		fmt.Fprintf(&b, "  %s = %s (%s)\n", src.Path, src.Value, src.Pattern)
	}
	return b.String(), nil
}

type releaseArgs struct {
	Project     string `json:"project"`
	Tag         string `json:"tag"`
	Bump        string `json:"bump"`
	Targets     string `json:"targets"`
	DryRun      *bool  `json:"dry_run"`
	Draft       bool   `json:"draft"`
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
		Dir: dir, Tag: a.Tag, Bump: a.Bump, Targets: a.Targets, Draft: a.Draft,
		DryRun: dry, Resume: a.Resume, PublishOnly: a.PublishOnly, NoCommit: a.NoCommit,
		Log: &log,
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
