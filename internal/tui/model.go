package tui

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/doctor"
	"github.com/abhi-vmlinuz/ship/internal/history"
	"github.com/abhi-vmlinuz/ship/internal/onboard"
	"github.com/abhi-vmlinuz/ship/internal/release"
	upd "github.com/abhi-vmlinuz/ship/internal/update"
)

type Screen int

const (
	ScreenDashboard Screen = iota
	ScreenLog
	ScreenHelp
	ScreenSettings
	ScreenDoctor
	ScreenHistory
	ScreenOnboard
)

type KeyType int

const (
	KeyRune KeyType = iota
	KeyUp
	KeyDown
	KeyEnter
	KeyEsc
	KeyBackspace
	KeyCtrlC
	KeyTab
	KeyLeft
	KeyRight
)

// KeyMsg is one decoded key press.
type KeyMsg struct {
	Type KeyType
	Rune rune
}

// TickMsg fires on the refresh timer.
type TickMsg time.Time

// AnimTickMsg fires rapidly while a job is running to animate spinners,
// elapsed timers, and active progress bars.
type AnimTickMsg time.Time

// RefreshMsg carries freshly collected project rows and detail.
type RefreshMsg struct {
	Projects []ProjectRow
	Detail   []string
	Run      *RunView
	Err      error
}

// JobEventMsg streams progress from a running job.
type JobEventMsg struct {
	Kind string // "log", "step", "done"
	Line string
	Err  error
}

// NotesMsg delivers the release notes preview.
type NotesMsg struct {
	Lines []string
}

// DoctorMsg delivers the result of the environment checks.
type DoctorMsg struct {
	Checks []doctor.Check
}

// SettingsMsg delivers loaded configuration for the settings screen.
type SettingsMsg struct {
	Global          config.Global
	Project         *config.Project
	Path            string
	DetectedLicense string
	UpdateInfo      upd.CheckResult
	Onboard         onboard.State
	Err             error
}

// OnboardMsg delivers the result of the one-time onboarding operation.
type OnboardMsg struct {
	Result onboard.Result
	Err    error
}

// UpdateCheckMsg delivers the result of a manual or automatic update check.
type UpdateCheckMsg struct {
	Result upd.CheckResult
	Err    error
}

// UpdateInstallMsg delivers the result of installing or rolling back an update.
type UpdateInstallMsg struct {
	Action string // "install" or "rollback"
	Result upd.InstallResult
	Err    error
}

// StatusMsg surfaces the result of an async CLI operation (save, add, scan, init).
type StatusMsg struct {
	Text    string
	Err     bool
	Refresh bool
}

// HistoryMsg delivers release history entries (equivalent to `ship log`).
type HistoryMsg struct {
	Entries []history.Entry
	Err     error
}

// Msg is anything Update accepts.
type Msg interface{}

// ProjectRow is one project in the list.
type ProjectRow struct {
	Name       string
	Path       string
	Forge      string
	Latest     string
	NextTag    string
	Targets    []string
	Formats    []string
	Tags       []string
	Adapter    string
	Asset      string
	Prerelease string
	Components []string
	Dirty      bool
	Journal    string
	Err        string
}

// Job is the running (or last finished) background job.
type Job struct {
	Kind    string
	Project string
	Step    string
	Running bool
	Started time.Time
	Err     error
}

// Effect is work the runtime must perform after Update.
type Effect interface{}

// Refresh re-collects project state.
type Refresh struct{}

// RefreshDoctor re-runs the environment checks.
type RefreshDoctor struct{}

// RunOnboard creates the machine-wide signing key and global config once.
type RunOnboard struct{}

// CheckUpdate looks up the newest release for the configured channel.
type CheckUpdate struct{}

// InstallUpdate verifies and installs the newest release for the configured channel.
type InstallUpdate struct{}

// RollbackUpdate restores the binary saved by the last update.
type RollbackUpdate struct{}

// OpenSettings loads configuration for the settings screen.
type OpenSettings struct {
	Path string
}

// SaveSettings writes edited configuration back to disk.
type SaveSettings struct {
	Global  config.Global
	Project *config.Project
	Path    string
}

// OpenHistory loads release history entries from state.
type OpenHistory struct{}

// AddProject registers a git repo in the fleet (equivalent to `ship add`).
type AddProject struct {
	Path  string
	Name  string
	Forge string
}

// ScanDir discovers and registers git repos under Root (equivalent to `ship scan --add`).
type ScanDir struct {
	Root string
}

// InitProject writes ship.toml in Path (equivalent to `ship init`).
type InitProject struct {
	Path    string
	Lang    string
	Formats string
}

// StartJob launches a background job.
type StartJob struct {
	Spec JobSpec
}

// Abort cancels the running job.
type Abort struct{}

// JobSpec describes a job to run.
type JobSpec struct {
	Kind        string // "release", "verify" or "version"
	Project     string
	Path        string
	Tag         string
	Bump        string
	Targets     string
	Formats     string
	Pre         string
	Stable      bool
	Draft       bool
	Retag       bool
	DryRun      bool
	Resume      bool
	PublishOnly bool
	NoCommit    bool
	NotesFile   string
}

// StepRow is one pipeline step on the run screen.
type StepRow struct {
	Name     string
	Status   string // pending, running, ok, skipped, failed
	Detail   string
	Hint     string
	Started  time.Time
	Duration time.Duration
}

// TargetRow is one build target on the run screen.
type TargetRow struct {
	Name     string
	Status   string // queued, building, ok, failed
	Artifact string
	Progress int // 0..100
	Size     string
	Started  time.Time
	Duration time.Duration
}

// ArtifactRow tracks a single release asset (checksums, signature, archive).
type ArtifactRow struct {
	Name   string
	Status string // pending, building, ok, failed
	Size   string
	Note   string
}

// RunView is the live release screen state.
type RunView struct {
	Project      string
	Tag          string
	PrevTag      string
	Bump         string
	DryRun       bool
	Branch       string
	Adapter      string
	Asset        string
	Prerelease   bool
	Retag        bool
	SignKey      string
	JournalPath  string
	Forge        string
	Formats      []string
	Started      time.Time
	Finished     time.Time
	Steps        []StepRow
	Targets      []TargetRow
	Artifacts    []string
	ArtifactRows []ArtifactRow
	Notes        []string
	Context      []string
	Done         bool
	Err          error
}

var pipelineSteps = []string{"preflight", "bump", "build", "package", "sign", "tag", "publish"}

func stepDefaultHint(name string) string {
	switch name {
	case "preflight":
		return "clean tree, auth, keys, targets ok"
	case "bump":
		return "version rewrite, commit"
	case "build":
		return "building targets matrix"
	case "package":
		return "tar.gz archives + checksums"
	case "sign":
		return "minisign"
	case "tag":
		return "push release tag"
	case "publish":
		return "github release"
	default:
		return ""
	}
}

func expectedArchiveName(project, tag, target string) string {
	ver := strings.TrimPrefix(tag, "v")
	if ver == "" {
		ver = "next"
	}
	osArch := strings.ReplaceAll(target, "/", "_")
	return fmt.Sprintf("%s_%s_%s.tar.gz", project, ver, osArch)
}

// NewRunView seeds a run for a project.
func expectedFlatName(name, target string) string {
	parts := strings.SplitN(target, "/", 2)
	if len(parts) != 2 {
		return name
	}
	return name + "-" + parts[0] + "-" + parts[1]
}

// NewRunView seeds a run for a project using the default bundled layout.
func NewRunView(project, tag string, targets, context []string) *RunView {
	return NewRunViewWith(project, tag, targets, context, "", nil)
}

// NewRunViewWith seeds a run honoring the project's asset mode and components.
func NewRunViewWith(project, tag string, targets, context []string, asset string, components []string) *RunView {
	r := &RunView{Project: project, Tag: tag, Context: context, Asset: asset}
	r.Prerelease = strings.Contains(strings.TrimPrefix(tag, "v"), "-")
	for _, s := range pipelineSteps {
		r.Steps = append(r.Steps, StepRow{Name: s, Status: "pending", Hint: stepDefaultHint(s)})
	}
	r.ArtifactRows = []ArtifactRow{
		{Name: "checksums.txt", Status: "pending", Note: "pending package step"},
		{Name: "checksums.txt.minisig", Status: "pending", Note: "pending sign step"},
	}
	for _, t := range targets {
		if asset == "flat" {
			names := components
			if len(names) == 0 {
				names = []string{project}
			}
			for _, n := range names {
				arch := expectedFlatName(n, t)
				r.ArtifactRows = append(r.ArtifactRows, ArtifactRow{Name: arch, Status: "pending", Note: "queued"})
			}
			r.Targets = append(r.Targets, TargetRow{Name: t, Status: "queued"})
			continue
		}
		arch := expectedArchiveName(project, tag, t)
		r.Targets = append(r.Targets, TargetRow{Name: t, Status: "queued", Artifact: arch})
		r.ArtifactRows = append(r.ArtifactRows, ArtifactRow{Name: arch, Status: "pending", Note: "queued"})
	}
	return r
}

// SeedFormats adds queued target rows for configured non-tar package formats.
// It is idempotent so it can be called after setting r.Formats or on refresh.
func (r *RunView) SeedFormats(targets []string) {
	if len(r.Formats) == 0 {
		return
	}
	have := map[string]bool{}
	for _, t := range r.Targets {
		have[t.Name] = true
	}
	for _, t := range targets {
		arch := t
		if _, a, ok := strings.Cut(t, "/"); ok {
			arch = a
		}
		for _, fm := range r.Formats {
			if fm == "tar.gz" {
				continue
			}
			label := arch + "/" + fm
			if have[label] {
				continue
			}
			have[label] = true
			r.Targets = append(r.Targets, TargetRow{Name: label, Status: "queued"})
		}
	}
}

var stepRE = regexp.MustCompile(`^\[\d+/\d+\] (\w+)(?: ok \(([^)]*)\)| skipped(?: \(([^)]*)\))?| failed: (.*))?$`)

func parseStepDuration(detail string) time.Duration {
	if detail == "" {
		return 0
	}
	if d, err := time.ParseDuration(detail); err == nil {
		return d
	}
	return 0
}

func (r *RunView) ensureArtifactRow(name string) *ArtifactRow {
	for i := range r.ArtifactRows {
		if r.ArtifactRows[i].Name == name {
			return &r.ArtifactRows[i]
		}
	}
	r.ArtifactRows = append(r.ArtifactRows, ArtifactRow{Name: name, Status: "pending"})
	return &r.ArtifactRows[len(r.ArtifactRows)-1]
}

// Apply folds one pipeline log line into the view.
func (r *RunView) Apply(line string) {
	now := time.Now()
	if m := stepRE.FindStringSubmatch(line); m != nil {
		stepName := m[1]
		for i := range r.Steps {
			if r.Steps[i].Name != stepName {
				continue
			}
			switch {
			case m[2] != "":
				r.Steps[i].Status = "ok"
				r.Steps[i].Detail = m[2]
				if d := parseStepDuration(m[2]); d > 0 {
					r.Steps[i].Duration = d
				} else if !r.Steps[i].Started.IsZero() {
					r.Steps[i].Duration = now.Sub(r.Steps[i].Started)
				}
				if stepName == "package" {
					if ar := r.ensureArtifactRow("checksums.txt"); ar.Status == "pending" {
						ar.Status = "ok"
						ar.Note = "ready"
					}
				}
				if stepName == "sign" {
					if ar := r.ensureArtifactRow("checksums.txt.minisig"); ar.Status == "pending" {
						ar.Status = "ok"
						ar.Note = "signed"
					}
				}
			case strings.Contains(line, " skipped"):
				r.Steps[i].Status = "skipped"
				r.Steps[i].Detail = m[3]
				if !r.Steps[i].Started.IsZero() {
					r.Steps[i].Duration = now.Sub(r.Steps[i].Started)
				}
			case m[4] != "":
				r.Steps[i].Status = "failed"
				r.Steps[i].Detail = m[4]
				if !r.Steps[i].Started.IsZero() {
					r.Steps[i].Duration = now.Sub(r.Steps[i].Started)
				}
				for j := range r.Targets {
					if r.Targets[j].Status == "building" {
						r.Targets[j].Status = "failed"
						r.Targets[j].Duration = now.Sub(r.Targets[j].Started)
					}
				}
			default:
				r.Steps[i].Status = "running"
				if r.Steps[i].Started.IsZero() {
					r.Steps[i].Started = now
				}
				if stepName == "build" {
					r.startNextQueuedTarget(now)
				}
				if stepName == "sign" {
					r.upsertOpRow("sign/minisig", "building", "checksums.txt.minisig", 45, now)
				}
			}
		}
		return
	}
	if rest, ok := strings.CutPrefix(line, "built "); ok {
		bin, target, found := strings.Cut(rest, " for ")
		if found {
			r.markTargetBuilt(target, bin, now)
		}
		return
	}
	if rest, ok := strings.CutPrefix(line, "would build "); ok {
		if bin, target, found := strings.Cut(rest, " for "); found {
			r.markTargetBuilt(target, bin, now)
		}
		return
	}
	if rest, ok := strings.CutPrefix(line, "packaged "); ok {
		name := strings.TrimSpace(rest)
		r.Artifacts = append(r.Artifacts, name)
		ar := r.ensureArtifactRow(name)
		ar.Status = "ok"
		ar.Note = "packaged"
		label := formatLabelForArtifact(name)
		if r.Asset == "flat" {
			for i := range r.Targets {
				if r.Targets[i].Name == label {
					r.Targets[i].Status = "ok"
					r.Targets[i].Progress = 100
					if i < len(r.Targets) && r.Targets[i].Artifact == "" {
						r.Targets[i].Artifact = name
					}
					return
				}
			}
		}
		r.upsertOpRow(label, "ok", name, 100, now)
		return
	}
	if rest, ok := strings.CutPrefix(line, "would package "); ok {
		name := strings.TrimSpace(rest)
		if ar := r.ensureArtifactRow(name); ar.Status == "pending" {
			ar.Note = "queued"
		}
		return
	}
	if rest, ok := strings.CutPrefix(line, "would archive "); ok {
		name := filepath.Base(strings.TrimSpace(rest))
		if ar := r.ensureArtifactRow(name); ar.Status == "pending" {
			ar.Note = "queued"
		}
		return
	}
	if rest, ok := strings.CutPrefix(line, "skipped "); ok {
		// e.g. "skipped rpm for linux/arm64: rpm for aarch64 needs an aarch64 host..."
		head, reason, _ := strings.Cut(rest, ":")
		fmtName, target, found := strings.Cut(strings.TrimSpace(head), " for ")
		if found {
			arch := strings.TrimSpace(target)
			if _, a, ok := strings.Cut(arch, "/"); ok {
				arch = a
			}
			label := arch + "/" + strings.TrimSpace(fmtName)
			r.upsertOpRow(label, "skipped", strings.TrimSpace(reason), 100, now)
		} else {
			r.upsertOpRow(strings.TrimSpace(head), "skipped", strings.TrimSpace(reason), 100, now)
		}
		return
	}
	if rest, ok := strings.CutPrefix(line, "uploaded "); ok {
		name := strings.TrimSpace(rest)
		ar := r.ensureArtifactRow(name)
		ar.Status = "ok"
		ar.Note = "uploaded"
		label := formatLabelForArtifact(name)
		for i := range r.Targets {
			if r.Targets[i].Artifact == name {
				r.Targets[i].Status = "ok"
				r.Targets[i].Progress = 100
				return
			}
		}
		if strings.HasPrefix(name, "checksums") {
			r.upsertOpRow("sign/minisig", "ok", name, 100, now)
			return
		}
		r.upsertOpRow(label, "ok", name, 100, now)
		return
	}
	if rest, ok := strings.CutPrefix(line, "signed "); ok {
		name := strings.TrimSpace(rest)
		r.Artifacts = append(r.Artifacts, name+" (signed)")
		ar := r.ensureArtifactRow(name)
		ar.Status = "ok"
		ar.Note = "signed"
		r.upsertOpRow("sign/minisig", "ok", name+".minisig", 100, now)
		return
	}
	if strings.Contains(line, "checksums.txt") && strings.Contains(line, "sign") {
		if ar := r.ensureArtifactRow("checksums.txt"); ar.Status == "pending" {
			ar.Status = "ok"
			ar.Note = "checksums ready"
		}
	}
}

func formatLabelForArtifact(name string) string {
	ext := "pkg"
	switch {
	case strings.HasSuffix(name, ".tar.gz"):
		ext = "tar.gz"
	case strings.HasSuffix(name, ".deb"):
		ext = "deb"
	case strings.HasSuffix(name, ".rpm"):
		ext = "rpm"
	case strings.HasSuffix(name, ".xbps"):
		ext = "xbps"
	}
	arch := ""
	switch {
	case strings.Contains(name, "amd64") || strings.Contains(name, "x86_64"):
		arch = "amd64"
	case strings.Contains(name, "arm64") || strings.Contains(name, "aarch64"):
		arch = "arm64"
	}
	if ext == "pkg" {
		for _, osName := range []string{"linux", "darwin", "windows"} {
			for _, a := range []string{"amd64", "arm64"} {
				suffix := "-" + osName + "-" + a
				if strings.HasSuffix(name, suffix) {
					comp := strings.TrimSuffix(name, suffix)
					return a + "/" + comp
				}
			}
		}
	}
	if arch != "" {
		return arch + "/" + ext
	}
	return ext
}

func (r *RunView) upsertOpRow(label, status, artifact string, progress int, now time.Time) {
	for i := range r.Targets {
		if r.Targets[i].Name == label {
			r.Targets[i].Status = status
			r.Targets[i].Progress = progress
			if artifact != "" {
				r.Targets[i].Artifact = artifact
			}
			if !r.Targets[i].Started.IsZero() {
				r.Targets[i].Duration = now.Sub(r.Targets[i].Started)
			}
			return
		}
	}
	r.Targets = append(r.Targets, TargetRow{
		Name:     label,
		Status:   status,
		Artifact: artifact,
		Progress: progress,
		Started:  now,
	})
}

func (r *RunView) startNextQueuedTarget(now time.Time) {
	for i := range r.Targets {
		if r.Targets[i].Status == "building" {
			return
		}
	}
	for i := range r.Targets {
		if r.Targets[i].Status == "queued" {
			r.Targets[i].Status = "building"
			r.Targets[i].Started = now
			if r.Targets[i].Progress < 10 {
				r.Targets[i].Progress = 12
			}
			for j := range r.ArtifactRows {
				if artifactMatchesTarget(r.ArtifactRows[j].Name, r.Targets[i].Name) && r.ArtifactRows[j].Status == "pending" {
					r.ArtifactRows[j].Status = "building"
					r.ArtifactRows[j].Note = "compiling..."
				}
			}
			return
		}
	}
}

func artifactMatchesTarget(name, target string) bool {
	if _, _, ok := strings.Cut(target, "/"); !ok {
		return strings.Contains(name, target)
	}
	osArch := strings.ReplaceAll(target, "/", "_")
	flat := strings.ReplaceAll(target, "/", "-")
	return strings.Contains(name, osArch) || strings.Contains(name, flat)
}

func (r *RunView) markTargetBuilt(target, bin string, now time.Time) {
	for i := range r.Targets {
		if r.Targets[i].Name == target {
			r.Targets[i].Status = "ok"
			r.Targets[i].Progress = 100
			if !r.Targets[i].Started.IsZero() {
				r.Targets[i].Duration = now.Sub(r.Targets[i].Started)
			}
			switch {
			case r.Asset == "flat":
				art := r.Targets[i].Artifact
				found := false
				for _, part := range strings.Split(art, ",") {
					if part == bin {
						found = true
					}
				}
				if !found {
					if art == "" {
						r.Targets[i].Artifact = bin
					} else {
						r.Targets[i].Artifact = art + "," + bin
					}
				}
			case r.Targets[i].Artifact == "" || strings.HasSuffix(r.Targets[i].Artifact, ".tar.gz"):
				r.Targets[i].Artifact = bin
			default:
				r.Targets[i].Artifact += "," + bin
			}
		}
	}
	for i := range r.ArtifactRows {
		if artifactMatchesTarget(r.ArtifactRows[i].Name, target) && r.ArtifactRows[i].Status != "ok" {
			r.ArtifactRows[i].Status = "building"
			r.ArtifactRows[i].Note = "built, awaiting package"
		}
	}
	r.startNextQueuedTarget(now)
}

// TickProgress smoothly animates active building targets between log events.
func (r *RunView) TickProgress(now time.Time) {
	for i := range r.Targets {
		if r.Targets[i].Status != "building" {
			continue
		}
		if r.Targets[i].Started.IsZero() {
			r.Targets[i].Started = now
		}
		r.Targets[i].Duration = now.Sub(r.Targets[i].Started)
		if r.Targets[i].Progress < 92 {
			step := 3
			if r.Targets[i].Progress > 70 {
				step = 1
			}
			r.Targets[i].Progress += step
		}
	}
}

// Elapsed returns the total duration of this run.
func (r *RunView) Elapsed(now time.Time) time.Duration {
	if r == nil || r.Started.IsZero() {
		return 0
	}
	if !r.Finished.IsZero() {
		return r.Finished.Sub(r.Started)
	}
	return now.Sub(r.Started)
}

// Field is one row of an editable form or settings category.
type Field struct {
	Key         string
	Label       string
	Desc        string
	Category    string
	Value       string
	Kind        string // text, toggle, choice, action
	Options     []string
	Bool        bool
	Placeholder string
}

// Form is a modal editor for release options or a version.
type Form struct {
	Title         string
	Action        string // release, version, attach, add, scan, init
	Project       string
	Path          string
	ExistingTag   string
	DefaultPre    string
	SavedPre      string
	AutoFilledTag bool
	Fields        []Field
	Selected      int
	Editing       bool
	FileBrowser   *FileBrowser
	Picker        *Picker
}

func newReleaseForm(row ProjectRow) *Form {
	asset := row.Asset
	if asset == "" {
		asset = "bundle"
	}
	pre := row.Prerelease
	existingTag := row.Latest
	if existingTag == "-" || existingTag == "?" {
		existingTag = ""
	}
	f := &Form{
		Title:       "release " + row.Name,
		Action:      "release",
		Project:     row.Name,
		Path:        row.Path,
		ExistingTag: existingTag,
		DefaultPre:  pre,
		Fields: []Field{
			{Key: "bump", Label: "Bump", Kind: "choice", Value: "patch", Options: []string{"patch", "minor", "major"}},
			{Key: "tag", Label: "Tag (empty = from bump)", Kind: "text"},
			{Key: "pre", Label: "Prerelease id", Kind: "text", Value: pre},
			{Key: "stable", Label: "Stable (final tag)", Kind: "toggle"},
			{Key: "targets", Label: "Targets", Kind: "multiselect", Value: strings.Join(row.Targets, ",")},
			{Key: "formats", Label: "Formats", Kind: "multiselect", Value: strings.Join(row.Formats, ",")},
			{Key: "asset", Label: "Asset mode", Kind: "readonly", Value: asset},
			{Key: "draft", Label: "Draft", Kind: "toggle"},
			{Key: "retag", Label: "Retag existing tag", Kind: "toggle"},
			{Key: "dry-run", Label: "Dry run", Kind: "toggle"},
			{Key: "resume", Label: "Resume", Kind: "toggle"},
			{Key: "publish-only", Label: "Publish only", Kind: "toggle"},
			{Key: "no-commit", Label: "No commit", Kind: "toggle"},
			{Key: "notes", Label: "Notes file", Kind: "file"},
		},
	}
	f.refreshTagPreview()
	return f
}

func (f *Form) field(key string) *Field {
	for i := range f.Fields {
		if f.Fields[i].Key == key {
			return &f.Fields[i]
		}
	}
	return nil
}

func (f *Form) value(key string) string {
	if fl := f.field(key); fl != nil {
		return fl.Value
	}
	return ""
}

func (f *Form) boolValue(key string) bool {
	if fl := f.field(key); fl != nil {
		return fl.Bool
	}
	return false
}

// derivedTag previews the tag that would be released from the current form
// values, including the stable/prerelease and retag rules.
func (f *Form) derivedTag() string {
	if f.Action != "release" {
		return ""
	}
	if tag := strings.TrimSpace(f.value("tag")); tag != "" {
		return tag
	}
	if f.boolValue("retag") && f.ExistingTag != "" {
		return f.ExistingTag
	}
	bump := f.value("bump")
	if bump == "" {
		bump = "patch"
	}
	pre := strings.TrimSpace(f.value("pre"))
	if f.boolValue("stable") {
		pre = ""
	} else if pre == "" {
		pre = f.DefaultPre
	}
	latest := f.ExistingTag
	tag, err := release.NextTagPre(latest, bump, pre)
	if err != nil {
		return ""
	}
	return tag
}

func (f *Form) refreshTagPreview() {
	if f.Action != "release" {
		return
	}
	fl := f.field("tag")
	if fl == nil {
		return
	}
	if auto := f.derivedTag(); auto != "" {
		fl.Placeholder = "(auto: " + auto + ")"
	} else {
		fl.Placeholder = "(auto from bump)"
	}
}

// afterFormFieldChange keeps coupled release options consistent: stable
// clears/restores the prerelease id, retag fills the existing tag, and the
// derived tag preview is recomputed.
func (m *Model) afterFormFieldChange(f *Form, key string) {
	if f.Action == "release" {
		switch key {
		case "stable":
			pre := f.field("pre")
			if pre != nil {
				if f.boolValue("stable") {
					if pre.Value != "" {
						f.SavedPre = pre.Value
						pre.Value = ""
					}
				} else if strings.TrimSpace(pre.Value) == "" {
					if f.SavedPre != "" {
						pre.Value = f.SavedPre
						f.SavedPre = ""
					} else if f.DefaultPre != "" {
						pre.Value = f.DefaultPre
					}
				}
			}
		case "retag":
			tag := f.field("tag")
			if f.boolValue("retag") {
				target := f.ExistingTag
				if target != "" {
					if tag != nil && strings.TrimSpace(tag.Value) == "" {
						tag.Value = target
						f.AutoFilledTag = true
					}
					m.Status = "retag target: " + target
				} else {
					m.Status = "no existing tag to retag"
				}
			} else if f.AutoFilledTag && tag != nil && tag.Value == f.ExistingTag {
				tag.Value = ""
				f.AutoFilledTag = false
			}
		}
	}
	f.refreshTagPreview()
}

func (m Model) adjustFormField(f *Form, delta int) Model {
	if f.Selected < 0 || f.Selected >= len(f.Fields) {
		return m
	}
	fl := &f.Fields[f.Selected]
	switch fl.Kind {
	case "toggle":
		want := delta > 0
		if fl.Bool != want {
			fl.Bool = want
			m.afterFormFieldChange(f, fl.Key)
		}
	case "choice":
		if cycleChoice(fl, delta) {
			m.afterFormFieldChange(f, fl.Key)
		}
	}
	return m
}

func cycleChoice(fl *Field, delta int) bool {
	if fl == nil || len(fl.Options) == 0 {
		return false
	}
	idx := 0
	for i, opt := range fl.Options {
		if opt == fl.Value {
			idx = i
			break
		}
	}
	idx = (idx + delta) % len(fl.Options)
	if idx < 0 {
		idx += len(fl.Options)
	}
	if fl.Options[idx] == fl.Value {
		return false
	}
	fl.Value = fl.Options[idx]
	return true
}

func newChoicePicker(fieldKey, title string, options []string, current string) *Picker {
	pk := &Picker{FieldKey: fieldKey, Title: title, Multi: false}
	for i, opt := range options {
		sel := opt == current
		if sel {
			pk.Cursor = i
		}
		pk.Options = append(pk.Options, PickerOption{Value: opt, Selected: sel})
	}
	return pk
}

func newVersionForm(row ProjectRow) *Form {
	return &Form{
		Title:   "set version: " + row.Name,
		Action:  "version",
		Project: row.Name,
		Path:    row.Path,
		Fields:  []Field{{Key: "version", Label: "New version", Kind: "text"}},
	}
}

func newAttachForm(row ProjectRow, formats []string) *Form {
	if len(formats) == 0 {
		formats = row.Formats
	}
	if len(formats) == 0 {
		formats = []string{"tar.gz"}
	}
	tag := row.Latest
	if tag == "-" || tag == "?" {
		tag = ""
	}
	tagOptions := sortedTags(row.Tags)
	if tag != "" {
		found := false
		for _, t := range tagOptions {
			if t == tag {
				found = true
				break
			}
		}
		if !found {
			tagOptions = append([]string{tag}, tagOptions...)
		}
	}
	tagField := Field{Key: "tag", Label: "Existing tag", Kind: "text", Value: tag}
	if len(tagOptions) > 0 {
		tagField.Kind = "choice"
		tagField.Options = tagOptions
		if tagField.Value == "" {
			tagField.Value = tagOptions[0]
		}
	}
	return &Form{
		Title:   "edit release: " + row.Name,
		Action:  "attach",
		Project: row.Name,
		Path:    row.Path,
		Fields: []Field{
			tagField,
			{Key: "formats", Label: "Formats (deb,rpm,xbps)", Kind: "multiselect", Value: strings.Join(formats, ",")},
			{Key: "notes", Label: "Notes file (optional)", Kind: "file"},
			{Key: "dry-run", Label: "Dry run", Kind: "toggle"},
		},
	}
}

func newVerifyForm(row ProjectRow) *Form {
	latest := row.Latest
	if latest == "-" || latest == "?" {
		latest = ""
	}
	tagOptions := sortedTags(row.Tags)
	if latest != "" {
		found := false
		for _, t := range tagOptions {
			if t == latest {
				found = true
				break
			}
		}
		if !found {
			tagOptions = append([]string{latest}, tagOptions...)
		}
	}
	tagField := Field{Key: "tag", Label: "Tag to verify", Kind: "text", Placeholder: "(latest release)"}
	if len(tagOptions) > 0 {
		tagField.Kind = "choice"
		tagField.Options = tagOptions
		tagField.Value = latest
		if tagField.Value == "" {
			tagField.Value = tagOptions[0]
		}
	}
	return &Form{
		Title:   "verify " + row.Name,
		Action:  "verify",
		Project: row.Name,
		Path:    row.Path,
		Fields:  []Field{tagField},
	}
}

// sortedTags returns release tags newest semver first, then non-semver tags.
func sortedTags(tags []string) []string {
	out := append([]string(nil), tags...)
	sort.SliceStable(out, func(i, j int) bool {
		vi, vj := semver.IsValid(out[i]), semver.IsValid(out[j])
		if vi && vj {
			return semver.Compare(out[i], out[j]) > 0
		}
		if vi != vj {
			return vi
		}
		return out[i] > out[j]
	})
	return out
}

func newAddProjectForm() *Form {
	return &Form{
		Title:  "add project (ship add)",
		Action: "add",
		Fields: []Field{
			{Key: "path", Label: "Repo path", Kind: "text", Value: "."},
			{Key: "name", Label: "Name override", Kind: "text"},
			{Key: "forge", Label: "Forge override", Kind: "choice", Value: "", Options: []string{"", "github", "gitlab"}},
		},
	}
}

func newScanForm() *Form {
	return &Form{
		Title:  "scan directory (ship scan --add)",
		Action: "scan",
		Fields: []Field{
			{Key: "root", Label: "Root directory", Kind: "text", Value: "."},
		},
	}
}

func newInitForm(defaultPath string) *Form {
	if defaultPath == "" {
		defaultPath = "."
	}
	return &Form{
		Title:  "init ship.toml (ship init)",
		Action: "init",
		Path:   defaultPath,
		Fields: []Field{
			{Key: "path", Label: "Project path", Kind: "text", Value: defaultPath},
			{Key: "lang", Label: "Adapter override", Kind: "choice", Value: "", Options: []string{"", "go", "rust", "node", "python", "shell", "generic"}},
			{Key: "formats", Label: "Package formats", Kind: "text", Placeholder: "deb,rpm,xbps (optional)"},
		},
	}
}

// Spec turns a release form into a job.
func (f *Form) Spec() JobSpec {
	spec := JobSpec{Kind: "release", Project: f.Project, Path: f.Path, Bump: "patch"}
	for _, fl := range f.Fields {
		switch fl.Key {
		case "bump":
			spec.Bump = fl.Value
		case "tag":
			spec.Tag = fl.Value
		case "targets":
			spec.Targets = fl.Value
		case "formats":
			spec.Formats = fl.Value
		case "pre":
			spec.Pre = strings.TrimSpace(fl.Value)
		case "stable":
			spec.Stable = fl.Bool
		case "draft":
			spec.Draft = fl.Bool
		case "retag":
			spec.Retag = fl.Bool
		case "dry-run":
			spec.DryRun = fl.Bool
		case "resume":
			spec.Resume = fl.Bool
		case "publish-only":
			spec.PublishOnly = fl.Bool
		case "no-commit":
			spec.NoCommit = fl.Bool
		case "notes":
			spec.NotesFile = fl.Value
		}
	}
	return spec
}

var settingsCategories = []string{
	"General",
	"Update",
	"Signing",
	"Project",
	"Packaging",
	"Projects",
	"Release",
	"Doctor",
	"Shortcuts",
}

// PickerOption is one row inside a dropdown checklist or single-select picker.
type PickerOption struct {
	Value    string
	Hint     string
	Selected bool
	Locked   bool
}

// Picker is a sleek inline/modal dropdown for multi-select (formats) or
// single-select (SPDX license) settings fields.
type Picker struct {
	FieldKey string
	Title    string
	Multi    bool
	Options  []PickerOption
	Cursor   int
}

var knownPackageFormats = []struct {
	value string
	hint  string
}{
	{"tar.gz", "portable archive (default)"},
	{"deb", "Debian / Ubuntu package"},
	{"rpm", "Fedora / RHEL package"},
	{"xbps", "Void Linux package"},
}

var knownTargets = []struct {
	value string
	hint  string
}{
	{"linux/amd64", "x86_64 Linux"},
	{"linux/arm64", "ARM64 Linux (Rust: cross linker)"},
}

var knownLicenses = []struct {
	value string
	hint  string
}{
	{"MIT", "permissive short license"},
	{"Apache-2.0", "permissive with patent grant"},
	{"GPL-3.0-only", "strong copyleft v3"},
	{"GPL-2.0-only", "strong copyleft v2"},
	{"BSD-3-Clause", "permissive 3-clause"},
	{"BSD-2-Clause", "permissive 2-clause"},
	{"ISC", "minimal permissive"},
	{"MPL-2.0", "weak file-level copyleft"},
	{"LGPL-3.0-only", "library copyleft"},
	{"Unlicense", "public domain dedication"},
	{"Proprietary", "closed / all rights reserved"},
}

func newFormatsPicker(current []string) *Picker {
	return buildFormatsPicker("package.formats", "SELECT PACKAGE FORMATS", current)
}

func buildFormatsPicker(fieldKey, title string, current []string) *Picker {
	set := map[string]bool{}
	if len(current) == 0 {
		set["tar.gz"] = true
	} else {
		for _, f := range current {
			set[strings.TrimSpace(f)] = true
		}
	}
	opts := make([]PickerOption, 0, len(knownPackageFormats))
	for _, kf := range knownPackageFormats {
		locked := kf.value == "tar.gz"
		hint := kf.hint
		if locked {
			hint = "required (updater contract)"
		}
		opts = append(opts, PickerOption{
			Value:    kf.value,
			Hint:     hint,
			Selected: locked || set[kf.value],
			Locked:   locked,
		})
	}
	return &Picker{
		FieldKey: fieldKey,
		Title:    title,
		Multi:    true,
		Options:  opts,
	}
}

func newReleaseFormatsPicker(current []string) *Picker {
	return buildFormatsPicker("formats", "SELECT PACKAGE FORMATS", current)
}

func newTargetsPicker(current []string) *Picker {
	return buildTargetsPicker("targets", "SELECT BUILD TARGETS", current)
}

func buildTargetsPicker(fieldKey, title string, current []string) *Picker {
	set := map[string]bool{}
	for _, t := range current {
		if t = strings.TrimSpace(t); t != "" {
			set[t] = true
		}
	}
	opts := make([]PickerOption, 0, len(knownTargets)+len(set))
	seen := map[string]bool{}
	for _, kt := range knownTargets {
		seen[kt.value] = true
		opts = append(opts, PickerOption{
			Value:    kt.value,
			Hint:     kt.hint,
			Selected: len(set) == 0 || set[kt.value],
		})
	}
	// Preserve project targets the built-in list does not know about.
	var extra []string
	for t := range set {
		if !seen[t] {
			extra = append(extra, t)
		}
	}
	sort.Strings(extra)
	for _, t := range extra {
		opts = append(opts, PickerOption{Value: t, Hint: "project target", Selected: true})
	}
	return &Picker{
		FieldKey: fieldKey,
		Title:    title,
		Multi:    true,
		Options:  opts,
	}
}

func newLicensePicker(current, detected string) *Picker {
	opts := make([]PickerOption, 0, len(knownLicenses))
	cursor := 0
	for i, kl := range knownLicenses {
		hint := kl.hint
		if detected != "" && kl.value == detected {
			hint = "detected from repo LICENSE"
		}
		sel := kl.value == current || (current == "" && kl.value == detected)
		if sel {
			cursor = i
		}
		opts = append(opts, PickerOption{
			Value:    kl.value,
			Hint:     hint,
			Selected: sel,
		})
	}
	return &Picker{
		FieldKey: "package.license",
		Title:    "SELECT SPDX LICENSE",
		Multi:    false,
		Options:  opts,
		Cursor:   cursor,
	}
}

// Settings is the two-pane Preferences & Operations Hub state.
type Settings struct {
	Category        int
	FocusRight      bool
	Selected        int
	Editing         bool
	EditBuf         string
	Picker          *Picker
	DetectedLicense string
	Dirty           bool
	Global          config.Global
	Project         *config.Project
	Path            string
	UpdateInfo      upd.CheckResult
	Onboard         onboard.State
	Fields          []Field
}

// NewSettings builds the editor for the global config and an optional project.
func NewSettings(g config.Global, p *config.Project, path string) *Settings {
	s := &Settings{Global: g, Project: p, Path: path, FocusRight: true}
	s.rebuild()
	return s
}

func (s *Settings) CategoryName() string {
	if s.Category < 0 || s.Category >= len(settingsCategories) {
		return settingsCategories[0]
	}
	return settingsCategories[s.Category]
}

// CategoryFields returns the fields belonging to the active category.
func (s *Settings) CategoryFields() []Field {
	cat := s.CategoryName()
	var out []Field
	for _, f := range s.Fields {
		if f.Category == cat {
			out = append(out, f)
		}
	}
	return out
}

func (s *Settings) rebuild() {
	s.Fields = []Field{
		// General
		{Key: "global.targets", Category: "General", Label: "Default Build Targets", Desc: "OS/arch matrix when a project has no override", Kind: "multiselect", Value: strings.Join(s.Global.Build.Targets, ",")},
		{Key: "global.concurrency", Category: "General", Label: "Build Concurrency", Desc: "Maximum number of parallel builds during a release", Kind: "text", Value: fmt.Sprint(s.Global.Build.Concurrency)},
		// Update (self-update preferences; signature checks are not configurable)
		{Key: "global.update.auto_check", Category: "Update", Label: "Automatic Update Checks", Desc: "Check for newer ship releases in the background; never installs automatically", Kind: "toggle", Bool: s.Global.Update.AutoCheck},
		{Key: "global.update.check_interval", Category: "Update", Label: "Check Interval", Desc: "How often the automatic check may query the release feed", Kind: "choice", Value: s.Global.Update.CheckInterval, Options: []string{"hourly", "daily", "weekly"}},
		{Key: "global.update.channel", Category: "Update", Label: "Update Channel", Desc: "stable follows final tags; beta also offers prereleases", Kind: "choice", Value: s.Global.Update.Channel, Options: []string{"stable", "beta"}},
		{Key: "op.update_check", Category: "Update", Label: "Check for Updates Now", Desc: "Query the release feed and refresh the cached status", Kind: "action", Value: "Check"},
		{Key: "op.update_install", Category: "Update", Label: "Install Available Update", Desc: "Verify, install and atomically replace the ship binary (ship update)", Kind: "action", Value: "Install"},
		{Key: "op.update_rollback", Category: "Update", Label: "Rollback Last Update", Desc: "Restore the previous ship binary (ship update --rollback)", Kind: "action", Value: "Rollback"},
		{Key: "update.status", Category: "Update", Label: "Update Status", Desc: "Cached result of the last check (never installed automatically)", Kind: "readonly", Value: upd.Summary(s.UpdateInfo)},
		// Signing
		{Key: "global.sign.key", Category: "Signing", Label: "Minisign Private Key", Desc: "Path to the secret key used to sign checksums.txt", Kind: "text", Value: s.Global.Sign.Key},
		{Key: "global.sign.public_key", Category: "Signing", Label: "Minisign Public Key", Desc: "Public key string embedded in verification checks", Kind: "text", Value: s.Global.Sign.PublicKey},
		{Key: "onboard.status", Category: "Signing", Label: "Onboarding", Desc: "Machine-wide key setup is one-time and shared by CLI and TUI", Kind: "readonly", Value: onboardLabel(s.Onboard)},
	}
	if !s.Onboard.Done {
		s.Fields = append(s.Fields, Field{Key: "op.onboard", Category: "Signing", Label: "Run Onboarding", Desc: "Generate the one-time minisign key pair and global config (ship onboard)", Kind: "action", Value: "Run"})
	}
	if s.Project != nil {
		p := s.Project
		s.Fields = append(s.Fields,
			Field{Key: "project.adapter", Category: "Project", Label: "Build Adapter", Desc: "Language/build adapter (multi for mixed-language workspaces with [[components]])", Kind: "choice", Value: p.Build.Adapter, Options: []string{"go", "rust", "node", "python", "shell", "generic", "multi"}},
			Field{Key: "project.asset", Category: "Project", Label: "Asset Packaging Mode", Desc: "bundle all binaries in one archive, per-bin archives, or flat raw binaries named <artifact>-<os>-<arch>", Kind: "choice", Value: p.Build.Asset, Options: []string{"", "bundle", "per-bin", "flat"}},
			Field{Key: "project.prerelease", Category: "Project", Label: "Prerelease Channel", Desc: "Prerelease identifier (e.g. beta) applied to releases and marked prerelease on the forge; use --stable to graduate", Kind: "text", Value: p.Prerelease},
			Field{Key: "project.components", Category: "Project", Label: "Workspace Components", Desc: "Detected build units in [[components]] (edit ship.toml directly)", Kind: "readonly", Value: componentsLabel(p.Components)},
			Field{Key: "project.targets", Category: "Project", Label: "Project Targets", Desc: "Override global OS/arch build matrix for this repo", Kind: "multiselect", Value: strings.Join(p.Build.Targets, ",")},
			Field{Key: "project.bins", Category: "Project", Label: "Binary Entries", Desc: "Comma-separated bin=pkg pairs to compile", Kind: "text", Value: strings.Join(p.Build.Bins, ",")},
			Field{Key: "project.command", Category: "Project", Label: "Custom Build Command", Desc: "Overrides adapter with a custom shell command (generic mode)", Kind: "text", Value: p.Build.Command},
			Field{Key: "project.payload", Category: "Project", Label: "Extra Payload Files", Desc: "Additional files or directories included in release archives", Kind: "text", Value: strings.Join(p.Payload.Files, ",")},
			Field{Key: "project.sign.key", Category: "Project", Label: "Project Signing Key", Desc: "Override the global minisign key for this project only", Kind: "text", Value: p.Sign.Key},
			// Packaging ([package] section in ship.toml)
			Field{Key: "package.formats", Category: "Packaging", Label: "Package Formats", Desc: "Choose installable formats to build beside the tarball", Kind: "multiselect", Value: strings.Join(p.Package.EffectiveFormats(), ",")},
			Field{Key: "package.maintainer", Category: "Packaging", Label: "Maintainer", Desc: "Package maintainer name and email (Name <you@example.com>)", Kind: "text", Value: p.Package.Maintainer},
			Field{Key: "package.description", Category: "Packaging", Label: "Description", Desc: "One-line summary shown in deb, rpm, and xbps metadata", Kind: "text", Value: p.Package.Description},
			Field{Key: "package.license", Category: "Packaging", Label: "License", Desc: licenseDesc(s.DetectedLicense), Kind: "select", Value: p.Package.License},
			Field{Key: "package.homepage", Category: "Packaging", Label: "Homepage", Desc: "Project URL embedded in package metadata", Kind: "text", Value: p.Package.Homepage},
		)
	}
	// Projects (fleet management CLI commands)
	s.Fields = append(s.Fields,
		Field{Key: "op.add", Category: "Projects", Label: "Add Project", Desc: "Register a local git repository in ship's fleet (ship add)", Kind: "action", Value: "Run"},
		Field{Key: "op.scan", Category: "Projects", Label: "Scan Directory", Desc: "Discover and register all git repos under a folder (ship scan --add)", Kind: "action", Value: "Run"},
		Field{Key: "op.init", Category: "Projects", Label: "Initialize ship.toml", Desc: "Generate a ship.toml config file in the project directory (ship init)", Kind: "action", Value: "Run"},
		Field{Key: "op.refresh", Category: "Projects", Label: "Refresh Fleet", Desc: "Re-scan registered projects, tags, and dirty state (ship ls)", Kind: "action", Value: "Run"},
	)
	// Release operations
	s.Fields = append(s.Fields,
		Field{Key: "op.release", Category: "Release", Label: "Start Release", Desc: "Configure bump, tag, targets, draft, or dry-run and ship (ship release)", Kind: "action", Value: "Open"},
		Field{Key: "op.attach", Category: "Release", Label: "Edit Release Packages / Notes", Desc: "Add & sign extra formats or replace notes for an existing release (ship attach)", Kind: "action", Value: "Open"},
		Field{Key: "op.verify", Category: "Release", Label: "Verify Release", Desc: "Choose a release tag, download assets and verify minisign signature & checksums (ship verify)", Kind: "action", Value: "Open"},
		Field{Key: "op.version", Category: "Release", Label: "Set Version", Desc: "Rewrite version strings across all configured source files (ship version set)", Kind: "action", Value: "Open"},
		Field{Key: "op.history", Category: "Release", Label: "Release History", Desc: "View past releases recorded in state/history.jsonl (ship log)", Kind: "action", Value: "Open"},
	)
	// Doctor
	s.Fields = append(s.Fields,
		Field{Key: "op.doctor", Category: "Doctor", Label: "Run Environment Checks", Desc: "Inspect Go, Rust, gh/glab auth, minisign, git, and keys (ship doctor)", Kind: "action", Value: "Open"},
	)
}

func onboardLabel(st onboard.State) string {
	if st.Done {
		return "complete (one-time setup already done)"
	}
	if st.Detail != "" {
		return "needed: " + st.Detail
	}
	return "needed"
}

func componentsLabel(comps []config.Component) string {
	if len(comps) == 0 {
		return "(single adapter)"
	}
	parts := make([]string, 0, len(comps))
	for _, c := range comps {
		parts = append(parts, fmt.Sprintf("%s:%s", c.Name, c.Adapter))
	}
	return strings.Join(parts, ", ")
}

func splitList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func isTargetField(key string) bool {
	return key == "targets" || strings.HasSuffix(key, ".targets")
}

func normalizeTargets(v string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, part := range splitList(v) {
		tg, err := adapter.ParseTarget(part)
		if err != nil {
			return nil, err
		}
		if seen[tg.String()] {
			continue
		}
		seen[tg.String()] = true
		out = append(out, tg.String())
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("select at least one target")
	}
	return out, nil
}

// Apply writes a committed field value into the underlying config.
func (s *Settings) Apply(f Field) error {
	switch f.Key {
	case "global.targets":
		targets, err := normalizeTargets(f.Value)
		if err != nil {
			return err
		}
		s.Global.Build.Targets = targets
	case "global.concurrency":
		var n int
		if _, err := fmt.Sscanf(f.Value, "%d", &n); err != nil || n < 1 {
			return fmt.Errorf("concurrency must be a positive number")
		}
		s.Global.Build.Concurrency = n
	case "global.sign.key":
		s.Global.Sign.Key = f.Value
	case "global.sign.public_key":
		s.Global.Sign.PublicKey = f.Value
	case "global.update.auto_check":
		s.Global.Update.AutoCheck = f.Bool
	case "global.update.check_interval":
		iv, err := upd.NormalizeInterval(f.Value)
		if err != nil {
			return err
		}
		s.Global.Update.CheckInterval = iv
	case "global.update.channel":
		ch, err := upd.NormalizeChannel(f.Value)
		if err != nil {
			return err
		}
		s.Global.Update.Channel = ch
	case "project.adapter":
		s.Project.Build.Adapter = f.Value
	case "project.asset":
		s.Project.Build.Asset = f.Value
	case "project.prerelease":
		s.Project.Prerelease = strings.TrimSpace(f.Value)
	case "project.targets":
		targets, err := normalizeTargets(f.Value)
		if err != nil {
			return err
		}
		s.Project.Build.Targets = targets
	case "project.bins":
		s.Project.Build.Bins = splitList(f.Value)
	case "project.command":
		s.Project.Build.Command = f.Value
	case "project.payload":
		s.Project.Payload.Files = splitList(f.Value)
	case "project.sign.key":
		s.Project.Sign.Key = f.Value
	case "package.formats":
		formats := splitList(f.Value)
		hasTar := false
		for _, fm := range formats {
			switch fm {
			case "tar.gz":
				hasTar = true
			case "deb", "rpm", "xbps":
			default:
				return fmt.Errorf("unknown package format %q (use tar.gz, deb, rpm, xbps)", fm)
			}
		}
		if !hasTar {
			formats = append([]string{"tar.gz"}, formats...)
		}
		s.Project.Package.Formats = formats
	case "package.maintainer":
		s.Project.Package.Maintainer = f.Value
	case "package.description":
		s.Project.Package.Description = f.Value
	case "package.license":
		s.Project.Package.License = f.Value
	case "package.homepage":
		s.Project.Package.Homepage = f.Value
	}
	return nil
}

// Model is the whole UI state. Update is pure.
type Model struct {
	Version      string
	Width        int
	Height       int
	NoColor      bool
	Projects     []ProjectRow
	Selected     int
	Filter       string
	Filtering    bool
	Screen       Screen
	Detail       []string
	Log          []string
	LogTimes     []string
	LogScroll    int
	Job          *Job
	Form         *Form
	Run          *RunView
	Settings     *Settings
	Doctor       []doctor.Check
	History      []history.Entry
	Status       string
	ShowProjects bool
	ShowThemes   bool
	ThemeIdx     int
	ThemePrev    int
	AnimFrame    int
	UpdateInfo   upd.CheckResult
	UpdateBusy   bool
	Onboard      onboard.State
	OnboardBusy  bool
	OnboardErr   string
	Quit         bool
}

const maxLogLines = 2000

func New() Model { return Model{Screen: ScreenDashboard} }

// FilteredProjects applies the current filter.
func (m Model) FilteredProjects() []ProjectRow {
	if m.Filter == "" {
		return m.Projects
	}
	f := strings.ToLower(m.Filter)
	var out []ProjectRow
	for _, p := range m.Projects {
		if strings.Contains(strings.ToLower(p.Name), f) || strings.Contains(strings.ToLower(p.Path), f) {
			out = append(out, p)
		}
	}
	return out
}

// SelectedProject returns the row under the cursor.
func (m Model) SelectedProject() (ProjectRow, bool) {
	ps := m.FilteredProjects()
	if m.Selected < 0 || m.Selected >= len(ps) {
		return ProjectRow{}, false
	}
	return ps[m.Selected], true
}

func (m *Model) clampSelected() {
	n := len(m.FilteredProjects())
	if n == 0 {
		m.Selected = 0
		return
	}
	if m.Selected >= n {
		m.Selected = n - 1
	}
	if m.Selected < 0 {
		m.Selected = 0
	}
}

func (m *Model) appendLog(line string) {
	now := time.Now().Format("15:04:05")
	line = strings.ReplaceAll(line, "\r\n", "\n")
	line = strings.ReplaceAll(line, "\r", "\n")
	for _, part := range strings.Split(line, "\n") {
		part = strings.TrimRight(part, " \t")
		if part == "" {
			continue
		}
		m.Log = append(m.Log, part)
		m.LogTimes = append(m.LogTimes, now)
	}
	if len(m.Log) > maxLogLines {
		m.Log = m.Log[len(m.Log)-maxLogLines:]
	}
	if len(m.LogTimes) > maxLogLines {
		m.LogTimes = m.LogTimes[len(m.LogTimes)-maxLogLines:]
	}
	m.LogScroll = len(m.Log)
}

func firstLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	for _, part := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(part); t != "" {
			return t
		}
	}
	return ""
}

// Update applies a message and returns the effects to run.
func (m Model) Update(msg Msg) (Model, []Effect) {
	switch msg := msg.(type) {
	case KeyMsg:
		return m.updateKey(msg)
	case RefreshMsg:
		m.Projects = msg.Projects
		m.Detail = msg.Detail
		if m.Job == nil || !m.Job.Running {
			m.Run = msg.Run
		}
		if msg.Err != nil {
			m.Status = msg.Err.Error()
		}
		m.clampSelected()
		return m, nil
	case JobEventMsg:
		return m.updateJob(msg)
	case NotesMsg:
		if m.Run != nil {
			m.Run.Notes = msg.Lines
		}
		return m, nil
	case DoctorMsg:
		m.Doctor = msg.Checks
		return m, nil
	case OnboardMsg:
		m.OnboardBusy = false
		if msg.Err != nil {
			m.OnboardErr = msg.Err.Error()
			m.Status = "onboarding failed: " + firstLine(msg.Err.Error())
			return m, nil
		}
		m.Onboard = msg.Result.State
		m.OnboardErr = ""
		m.Status = msg.Result.Message
		m.Screen = ScreenDashboard
		if m.Settings != nil {
			m.Settings.Onboard = msg.Result.State
			m.Settings.rebuild()
		}
		m.appendLog(msg.Result.Message)
		if msg.Result.Created {
			return m, []Effect{Refresh{}}
		}
		return m, nil
	case UpdateCheckMsg:
		res := msg.Result
		if msg.Err != nil && res.Error == "" {
			res.Error = msg.Err.Error()
		}
		if msg.Err != nil && res.CheckedAt == "" {
			res.CheckedAt = time.Now().UTC().Format(time.RFC3339)
		}
		m.UpdateInfo = res
		if m.Settings != nil {
			m.Settings.UpdateInfo = res
			m.Settings.rebuild()
		}
		m.Status = upd.Summary(res)
		if msg.Err != nil {
			m.appendLog("update check failed: " + msg.Err.Error())
		} else {
			m.appendLog(m.Status)
		}
		return m, nil
	case UpdateInstallMsg:
		m.UpdateBusy = false
		if msg.Err != nil {
			m.Status = "update " + msg.Action + " failed: " + firstLine(msg.Err.Error())
			m.appendLog(m.Status)
			return m, nil
		}
		m.Status = msg.Result.Message
		m.appendLog(m.Status)
		if msg.Action == "install" && msg.Result.Updated {
			m.UpdateInfo.Available = false
			if msg.Result.To != "" {
				m.UpdateInfo.Latest = msg.Result.To
			}
			m.Status += " (restart ship to run the new binary)"
			if m.Settings != nil {
				m.Settings.UpdateInfo = m.UpdateInfo
				m.Settings.rebuild()
			}
		}
		if msg.Action == "rollback" && msg.Result.Updated {
			m.Status += " (restart ship to use the restored binary)"
		}
		return m, nil
	case SettingsMsg:
		if msg.Err != nil {
			m.Status = msg.Err.Error()
			return m, nil
		}
		m.Settings = NewSettings(msg.Global, msg.Project, msg.Path)
		m.Settings.DetectedLicense = msg.DetectedLicense
		m.Settings.UpdateInfo = msg.UpdateInfo
		m.Settings.Onboard = msg.Onboard
		m.Settings.rebuild()
		m.Screen = ScreenSettings
		return m, nil
	case StatusMsg:
		m.Status = msg.Text
		m.appendLog(msg.Text)
		if !msg.Err && msg.Text == "settings saved" && m.Settings != nil {
			m.Settings.Dirty = false
		}
		if msg.Refresh {
			return m, []Effect{Refresh{}}
		}
		return m, nil
	case HistoryMsg:
		if msg.Err != nil {
			m.Status = "history failed: " + msg.Err.Error()
			return m, nil
		}
		m.History = msg.Entries
		m.Screen = ScreenHistory
		return m, nil
	case AnimTickMsg:
		if m.Job != nil && m.Job.Running {
			m.AnimFrame++
			if m.Run != nil {
				m.Run.TickProgress(time.Time(msg))
			}
		}
		return m, nil
	case TickMsg:
		if m.Job != nil && m.Job.Running {
			return m, nil
		}
		return m, []Effect{Refresh{}}
	}
	return m, nil
}

func (m Model) updateKey(k KeyMsg) (Model, []Effect) {
	if k.Type == KeyCtrlC {
		m.Quit = true
		return m, nil
	}
	if m.Form != nil {
		return m.updateForm(k)
	}
	if m.Filtering {
		switch {
		case k.Type == KeyEsc:
			m.Filtering = false
			m.Filter = ""
		case k.Type == KeyEnter:
			m.Filtering = false
		case k.Type == KeyBackspace:
			if r := []rune(m.Filter); len(r) > 0 {
				m.Filter = string(r[:len(r)-1])
			}
		case k.Type == KeyRune:
			m.Filter += string(k.Rune)
		case k.Type == KeyUp:
			m.Selected--
		case k.Type == KeyDown:
			m.Selected++
		}
		m.clampSelected()
		return m, nil
	}
	switch m.Screen {
	case ScreenHelp:
		if k.Type == KeyEsc || (k.Type == KeyRune && k.Rune == '?') {
			m.Screen = ScreenDashboard
		}
		return m, nil
	case ScreenLog:
		switch {
		case k.Type == KeyEsc:
			m.Screen = ScreenDashboard
		case k.Type == KeyRune && k.Rune == 'j':
			m.LogScroll++
		case k.Type == KeyRune && k.Rune == 'k':
			if m.LogScroll > 0 {
				m.LogScroll--
			}
		case k.Type == KeyRune && k.Rune == 'G':
			m.LogScroll = len(m.Log)
		case k.Type == KeyRune && k.Rune == 'q':
			m.Quit = true
		}
		return m, nil
	case ScreenDoctor:
		switch {
		case k.Type == KeyEsc:
			m.Screen = ScreenDashboard
		case k.Type == KeyRune && k.Rune == 'r':
			return m, []Effect{RefreshDoctor{}}
		}
		return m, nil
	case ScreenHistory:
		switch {
		case k.Type == KeyEsc:
			m.Screen = ScreenDashboard
		case k.Type == KeyRune && k.Rune == 'r':
			return m, []Effect{OpenHistory{}}
		case k.Type == KeyRune && k.Rune == 'q':
			m.Quit = true
		}
		return m, nil
	case ScreenOnboard:
		switch {
		case k.Type == KeyEnter || (k.Type == KeyRune && (k.Rune == 'r' || k.Rune == 'R')):
			if m.OnboardBusy {
				return m, nil
			}
			if m.Onboard.Done {
				m.Screen = ScreenDashboard
				return m, nil
			}
			m.OnboardBusy = true
			m.OnboardErr = ""
			m.Status = "creating signing key and global config..."
			return m, []Effect{RunOnboard{}}
		case k.Type == KeyRune && k.Rune == 'q':
			m.Quit = true
		}
		return m, nil
	case ScreenSettings:
		return m.updateSettings(k)
	}

	if m.ShowThemes {
		switch {
		case k.Type == KeyEsc || (k.Type == KeyRune && k.Rune == 'q') || (k.Type == KeyRune && k.Rune == 't'):
			m.ThemeIdx = m.ThemePrev
			m.ShowThemes = false
			m.Status = "theme unchanged: " + m.theme().Name
		case k.Type == KeyEnter:
			m.ShowThemes = false
			saveTheme(m.theme().ID)
			m.Status = "theme set: " + m.theme().Name
		case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
			if m.ThemeIdx < len(AvailableThemes)-1 {
				m.ThemeIdx++
			} else {
				m.ThemeIdx = 0
			}
		case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
			if m.ThemeIdx > 0 {
				m.ThemeIdx--
			} else {
				m.ThemeIdx = len(AvailableThemes) - 1
			}
		}
		return m, nil
	}
	if m.ShowProjects {
		switch {
		case k.Type == KeyEsc || (k.Type == KeyRune && k.Rune == 'p') || k.Type == KeyTab:
			m.ShowProjects = false
		case k.Type == KeyEnter:
			m.ShowProjects = false
			m.clampSelected()
			return m, []Effect{Refresh{}}
		case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
			m.Selected++
			m.clampSelected()
		case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
			m.Selected--
			m.clampSelected()
		case k.Type == KeyRune && k.Rune == 'g':
			m.Selected = 0
		case k.Type == KeyRune && k.Rune == 'G':
			m.Selected = len(m.FilteredProjects()) - 1
			m.clampSelected()
		case k.Type == KeyRune && k.Rune == '/':
			m.Filtering = true
		case k.Type == KeyRune && k.Rune == 'q':
			m.ShowProjects = false
		}
		return m, nil
	}
	busy := m.Job != nil && m.Job.Running
	switch {
	case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
		m.Selected++
		m.clampSelected()
		return m, []Effect{Refresh{}}
	case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
		m.Selected--
		m.clampSelected()
		return m, []Effect{Refresh{}}
	case k.Type == KeyRune && k.Rune == 'g':
		m.Selected = 0
	case k.Type == KeyRune && k.Rune == 'G':
		m.Selected = len(m.FilteredProjects()) - 1
	case k.Type == KeyRune && (k.Rune == 'p' || false), k.Type == KeyTab:
		m.ShowProjects = true
		return m, nil
	case k.Type == KeyRune && k.Rune == 't':
		m.ThemePrev = m.ThemeIdx
		m.ShowThemes = true
		return m, nil
	case k.Type == KeyRune && k.Rune == '/':
		m.Filtering = true
	case k.Type == KeyRune && k.Rune == 'r':
		if row, ok := m.SelectedProject(); ok {
			if busy {
				m.Status = "job running: wait for it to finish"
			} else {
				m.Status = ""
				m.Form = newReleaseForm(row)
			}
		}
	case k.Type == KeyRune && k.Rune == 'a':
		if row, ok := m.SelectedProject(); ok {
			if busy {
				m.Status = "job running: wait for it to finish"
			} else {
				m.Status = ""
				m.Form = newAttachForm(row, nil)
			}
		}
	case k.Type == KeyRune && k.Rune == 'V':
		if row, ok := m.SelectedProject(); ok {
			m.Status = ""
			m.Form = newVersionForm(row)
		}
	case k.Type == KeyRune && k.Rune == 'v':
		if row, ok := m.SelectedProject(); ok {
			if busy {
				m.Status = "job running: wait for it to finish"
			} else {
				m.Status = ""
				m.Form = newVerifyForm(row)
			}
		}
	case k.Type == KeyRune && k.Rune == 's':
		m.Status = ""
		path := ""
		if row, ok := m.SelectedProject(); ok {
			path = row.Path
		}
		return m, []Effect{OpenSettings{Path: path}}
	case k.Type == KeyRune && k.Rune == 'd':
		m.Screen = ScreenDoctor
		return m, []Effect{RefreshDoctor{}}
	case k.Type == KeyRune && k.Rune == 'H':
		return m, []Effect{OpenHistory{}}
	case k.Type == KeyRune && k.Rune == 'l':
		m.Screen = ScreenLog
		m.LogScroll = len(m.Log)
	case k.Type == KeyRune && k.Rune == '?':
		m.Screen = ScreenHelp
	case k.Type == KeyRune && k.Rune == 'x':
		if busy {
			m.Status = "aborting job"
			return m, []Effect{Abort{}}
		}
	case k.Type == KeyRune && k.Rune == 'q':
		if busy {
			m.Status = "job running: wait, x aborts, Ctrl-C quits"
		} else {
			m.Quit = true
		}
	}
	m.clampSelected()
	return m, nil
}

func (m Model) updateForm(k KeyMsg) (Model, []Effect) {
	f := m.Form
	if f.FileBrowser != nil {
		fb := f.FileBrowser
		switch {
		case k.Type == KeyEsc:
			f.FileBrowser = nil
			m.Status = "file selection cancelled"
		case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
			if fb.Cursor < len(fb.Entries)-1 {
				fb.Cursor++
			}
		case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
			if fb.Cursor > 0 {
				fb.Cursor--
			}
		case k.Type == KeyLeft || k.Type == KeyBackspace || (k.Type == KeyRune && k.Rune == 'h'):
			parent := filepath.Dir(fb.Dir)
			if parent != fb.Dir {
				fb.Load(parent)
			}
		case k.Type == KeyEnter || k.Type == KeyRight || (k.Type == KeyRune && k.Rune == 'l'):
			if fb.Cursor >= 0 && fb.Cursor < len(fb.Entries) {
				ent := fb.Entries[fb.Cursor]
				if ent.IsDir {
					fb.Load(ent.Path)
				} else if k.Type == KeyEnter {
					for i := range f.Fields {
						if f.Fields[i].Key == fb.FieldKey {
							f.Fields[i].Value = ent.Path
						}
					}
					f.FileBrowser = nil
					m.Status = "selected " + ent.Name
				}
			}
		}
		return m, nil
	}
	if f.Picker != nil {
		pk := f.Picker
		switch {
		case k.Type == KeyEsc:
			f.Picker = nil
			m.Status = "selection cancelled"
		case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
			if pk.Cursor < len(pk.Options)-1 {
				pk.Cursor++
			}
		case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
			if pk.Cursor > 0 {
				pk.Cursor--
			}
		case k.Type == KeyRune && k.Rune == ' ':
			if pk.Multi {
				opt := &pk.Options[pk.Cursor]
				if opt.Locked {
					m.Status = opt.Value + " is required for the updater contract"
				} else {
					opt.Selected = !opt.Selected
				}
			} else {
				for i := range pk.Options {
					pk.Options[i].Selected = i == pk.Cursor
				}
			}
		case k.Type == KeyEnter:
			var chosen []string
			if pk.Multi {
				for _, opt := range pk.Options {
					if opt.Selected {
						chosen = append(chosen, opt.Value)
					}
				}
			} else if len(pk.Options) > 0 {
				chosen = []string{pk.Options[pk.Cursor].Value}
			}
			if isTargetField(pk.FieldKey) && len(chosen) == 0 {
				m.Status = "select at least one target"
				return m, nil
			}
			for i := range f.Fields {
				if f.Fields[i].Key == pk.FieldKey {
					f.Fields[i].Value = strings.Join(chosen, ",")
					break
				}
			}
			f.Picker = nil
			f.refreshTagPreview()
			m.Status = "selected " + pk.FieldKey + ": " + strings.Join(chosen, ",")
		}
		return m, nil
	}
	if f.Editing {
		switch {
		case k.Type == KeyEsc:
			f.Editing = false
		case k.Type == KeyEnter:
			f.Editing = false
			f.refreshTagPreview()
		case k.Type == KeyBackspace:
			if r := []rune(f.Fields[f.Selected].Value); len(r) > 0 {
				f.Fields[f.Selected].Value = string(r[:len(r)-1])
			}
		case k.Type == KeyRune:
			f.Fields[f.Selected].Value += string(k.Rune)
		}
		return m, nil
	}
	switch {
	case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
		if f.Selected < len(f.Fields)-1 {
			f.Selected++
		}
	case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
		if f.Selected > 0 {
			f.Selected--
		}
	case k.Type == KeyLeft:
		m = m.adjustFormField(f, -1)
	case k.Type == KeyRight:
		m = m.adjustFormField(f, 1)
	case k.Type == KeyEsc:
		m.Form = nil
	case k.Type == KeyRune && k.Rune == 'R':
		switch f.Action {
		case "add":
			var path, name, forge string
			for _, fl := range f.Fields {
				switch fl.Key {
				case "path":
					path = strings.TrimSpace(fl.Value)
				case "name":
					name = strings.TrimSpace(fl.Value)
				case "forge":
					forge = strings.TrimSpace(fl.Value)
				}
			}
			if path == "" {
				path = "."
			}
			m.Form = nil
			m.Status = "adding project: " + path
			return m, []Effect{AddProject{Path: path, Name: name, Forge: forge}}
		case "scan":
			root := strings.TrimSpace(f.Fields[0].Value)
			if root == "" {
				root = "."
			}
			m.Form = nil
			m.Status = "scanning: " + root
			return m, []Effect{ScanDir{Root: root}}
		case "init":
			var path, lang, formats string
			for _, fl := range f.Fields {
				switch fl.Key {
				case "path":
					path = strings.TrimSpace(fl.Value)
				case "lang":
					lang = strings.TrimSpace(fl.Value)
				case "formats":
					formats = strings.TrimSpace(fl.Value)
				}
			}
			m.Form = nil
			m.Status = "initializing ship.toml: " + path
			return m, []Effect{InitProject{Path: path, Lang: lang, Formats: formats}}
		}
		spec := f.Spec()
		if f.Action == "version" {
			spec = JobSpec{Kind: "version", Project: f.Project, Path: f.Path, Tag: f.Fields[0].Value}
		}
		if f.Action == "attach" {
			spec = JobSpec{Kind: "attach", Project: f.Project, Path: f.Path}
			for _, fl := range f.Fields {
				switch fl.Key {
				case "tag":
					spec.Tag = strings.TrimSpace(fl.Value)
				case "formats":
					spec.Formats = strings.TrimSpace(fl.Value)
				case "notes":
					spec.NotesFile = strings.TrimSpace(fl.Value)
				case "dry-run":
					spec.DryRun = fl.Bool
				}
			}
		}
		if f.Action == "verify" {
			spec = JobSpec{Kind: "verify", Project: f.Project, Path: f.Path, Tag: strings.TrimSpace(f.value("tag"))}
		}
		m.Form = nil
		m.Job = &Job{Kind: spec.Kind, Project: spec.Project, Running: true, Started: time.Now()}
		if spec.Kind == "release" {
			tag := spec.Tag
			prevTag := ""
			branch, adapterName, signKey, forge, asset := "", "", "", "", ""
			var components []string
			if row, ok := m.SelectedProject(); ok && row.Name == spec.Project {
				prevTag = row.Latest
				forge = row.Forge
				adapterName = row.Adapter
				asset = row.Asset
				components = row.Components
				if tag == "" {
					pre := row.Prerelease
					if spec.Stable {
						pre = ""
					} else if spec.Pre != "" {
						pre = spec.Pre
					}
					if next, err := release.NextTagPre(row.Latest, spec.Bump, pre); err == nil {
						tag = next
					} else {
						tag = row.NextTag
					}
				}
			}
			if m.Run != nil {
				if branch == "" {
					branch = m.Run.Branch
				}
				if adapterName == "" {
					adapterName = m.Run.Adapter
				}
				if signKey == "" {
					signKey = m.Run.SignKey
				}
			}
			m.Run = NewRunViewWith(spec.Project, tag, splitList(spec.Targets), m.Detail, asset, components)
			m.Run.PrevTag = prevTag
			m.Run.Bump = spec.Bump
			m.Run.DryRun = spec.DryRun
			m.Run.Branch = branch
			m.Run.Adapter = adapterName
			m.Run.SignKey = signKey
			m.Run.Forge = forge
			m.Run.Asset = asset
			m.Run.Formats = splitList(spec.Formats)
			m.Run.SeedFormats(splitList(spec.Targets))
			m.Run.Prerelease = strings.Contains(strings.TrimPrefix(tag, "v"), "-")
			m.Run.Retag = spec.Retag
			m.Run.Started = time.Now()
		}
		return m, []Effect{StartJob{Spec: spec}}
	case k.Type == KeyEnter || k.Type == KeyRune && k.Rune == ' ':
		fl := &f.Fields[f.Selected]
		switch fl.Kind {
		case "toggle":
			fl.Bool = !fl.Bool
			m.afterFormFieldChange(f, fl.Key)
		case "choice":
			if k.Type == KeyEnter && len(fl.Options) > 0 {
				f.Picker = newChoicePicker(fl.Key, "SELECT "+strings.ToUpper(fl.Label), fl.Options, fl.Value)
			} else if cycleChoice(fl, 1) {
				m.afterFormFieldChange(f, fl.Key)
			}
		case "text":
			if k.Type == KeyEnter {
				f.Editing = true
			}
		case "multiselect":
			switch fl.Key {
			case "targets":
				f.Picker = newTargetsPicker(splitList(fl.Value))
			case "formats":
				f.Picker = newReleaseFormatsPicker(splitList(fl.Value))
			}
		case "readonly":
			m.Status = fl.Label + " is configured in Preferences (press Esc, then s)"
		case "file":
			startDir := f.Path
			if fl.Value != "" {
				startDir = filepath.Dir(fl.Value)
			}
			f.FileBrowser = NewFileBrowser(fl.Key, startDir)
		}
	}
	return m, nil
}

func licenseDesc(detected string) string {
	if detected != "" {
		return fmt.Sprintf("SPDX identifier for rpm/xbps metadata (repo LICENSE detected: %s)", detected)
	}
	return "SPDX identifier for rpm/xbps metadata (no LICENSE file found in repo)"
}

func (m Model) updateSettings(k KeyMsg) (Model, []Effect) {
	s := m.Settings
	if s == nil {
		return m, nil
	}
	if s.Picker != nil {
		pk := s.Picker
		switch {
		case k.Type == KeyEsc:
			s.Picker = nil
			m.Status = "cancelled"
		case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
			if pk.Cursor < len(pk.Options)-1 {
				pk.Cursor++
			}
		case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
			if pk.Cursor > 0 {
				pk.Cursor--
			}
		case k.Type == KeyRune && k.Rune == ' ':
			if pk.Multi {
				if pk.Options[pk.Cursor].Locked {
					m.Status = pk.Options[pk.Cursor].Value + " is required for the updater contract"
				} else {
					pk.Options[pk.Cursor].Selected = !pk.Options[pk.Cursor].Selected
				}
			} else {
				for i := range pk.Options {
					pk.Options[i].Selected = i == pk.Cursor
				}
			}
		case k.Type == KeyEnter:
			var chosen []string
			for _, opt := range pk.Options {
				if opt.Selected {
					chosen = append(chosen, opt.Value)
				}
			}
			if isTargetField(pk.FieldKey) && len(chosen) == 0 {
				m.Status = "select at least one target"
				return m, nil
			}
			val := strings.Join(chosen, ",")
			if !pk.Multi {
				val = pk.Options[pk.Cursor].Value
			}
			if err := s.Apply(Field{Key: pk.FieldKey, Value: val}); err != nil {
				m.Status = err.Error()
			} else {
				s.Dirty = true
				m.Status = "updated " + pk.FieldKey + " (press w to save)"
			}
			s.Picker = nil
			s.rebuild()
		}
		return m, nil
	}
	catFields := s.CategoryFields()
	if s.Editing {
		switch {
		case k.Type == KeyEsc:
			s.Editing = false
			s.EditBuf = ""
			m.Status = "edit cancelled"
		case k.Type == KeyEnter:
			if s.Selected >= 0 && s.Selected < len(catFields) {
				fl := catFields[s.Selected]
				fl.Value = s.EditBuf
				if err := s.Apply(fl); err != nil {
					m.Status = err.Error()
				} else {
					s.Dirty = true
					m.Status = "updated " + fl.Label + " (press w to save)"
				}
				s.rebuild()
			}
			s.Editing = false
			s.EditBuf = ""
		case k.Type == KeyBackspace:
			if r := []rune(s.EditBuf); len(r) > 0 {
				s.EditBuf = string(r[:len(r)-1])
			}
		case k.Type == KeyRune:
			s.EditBuf += string(k.Rune)
		}
		return m, nil
	}

	switch {
	case k.Type == KeyTab:
		s.FocusRight = !s.FocusRight
		return m, nil
	case k.Type == KeyRune && k.Rune == 'h':
		s.FocusRight = false
		return m, nil
	case k.Type == KeyRune && k.Rune == 'l':
		s.FocusRight = true
		return m, nil
	case k.Type == KeyLeft || k.Type == KeyRight:
		if !s.FocusRight {
			if k.Type == KeyRight {
				s.FocusRight = true
			}
			return m, nil
		}
		fields := s.CategoryFields()
		changesOption := false
		if s.Selected >= 0 && s.Selected < len(fields) {
			kind := fields[s.Selected].Kind
			changesOption = kind == "toggle" || kind == "choice"
		}
		if changesOption {
			delta := -1
			if k.Type == KeyRight {
				delta = 1
			}
			return m.adjustSettingsField(delta), nil
		}
		if k.Type == KeyLeft {
			s.FocusRight = false
		}
		return m, nil
	case k.Type == KeyRune && k.Rune == 'w':
		return m, []Effect{SaveSettings{Global: s.Global, Project: s.Project, Path: s.Path}}
	case k.Type == KeyEsc:
		if s.FocusRight {
			s.FocusRight = false
		} else {
			m.Screen = ScreenDashboard
			m.Settings = nil
		}
		return m, nil
	}

	// Sidebar category navigation
	if !s.FocusRight {
		switch {
		case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
			if s.Category < len(settingsCategories)-1 {
				s.Category++
				s.Selected = 0
			}
		case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
			if s.Category > 0 {
				s.Category--
				s.Selected = 0
			}
		case k.Type == KeyEnter:
			s.FocusRight = true
		case k.Type == KeyRune && k.Rune == 'q':
			m.Screen = ScreenDashboard
			m.Settings = nil
		}
		return m, nil
	}

	// Right pane field navigation & activation
	if len(catFields) == 0 {
		return m, nil
	}
	if s.Selected >= len(catFields) {
		s.Selected = len(catFields) - 1
	}
	switch {
	case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
		if s.Selected < len(catFields)-1 {
			s.Selected++
		}
	case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
		if s.Selected > 0 {
			s.Selected--
		}
	case k.Type == KeyRune && k.Rune == 'q':
		m.Screen = ScreenDashboard
		m.Settings = nil
	case k.Type == KeyEnter || (k.Type == KeyRune && k.Rune == ' '):
		fl := catFields[s.Selected]
		switch fl.Kind {
		case "toggle":
			fl.Bool = !fl.Bool
			if err := s.Apply(fl); err == nil {
				s.Dirty = true
				m.Status = "updated " + fl.Label + " (press w to save)"
			}
			s.rebuild()
		case "choice":
			for i, o := range fl.Options {
				if o == fl.Value {
					fl.Value = fl.Options[(i+1)%len(fl.Options)]
					break
				}
			}
			if err := s.Apply(fl); err == nil {
				s.Dirty = true
				m.Status = "updated " + fl.Label + " (press w to save)"
			}
			s.rebuild()
		case "text":
			s.Editing = true
			s.EditBuf = fl.Value
		case "multiselect":
			switch fl.Key {
			case "package.formats":
				if s.Project != nil {
					s.Picker = newFormatsPicker(s.Project.Package.EffectiveFormats())
				}
			case "global.targets":
				s.Picker = buildTargetsPicker("global.targets", "SELECT DEFAULT BUILD TARGETS", splitList(fl.Value))
			case "project.targets":
				s.Picker = buildTargetsPicker("project.targets", "SELECT PROJECT BUILD TARGETS", splitList(fl.Value))
			}
		case "select":
			if fl.Key == "package.license" && s.Project != nil {
				s.Picker = newLicensePicker(s.Project.Package.License, s.DetectedLicense)
			}
		case "action":
			return m.runSettingsAction(fl.Key)
		}
	}
	return m, nil
}

func (m Model) adjustSettingsField(delta int) Model {
	s := m.Settings
	fields := s.CategoryFields()
	if s.Selected < 0 || s.Selected >= len(fields) {
		return m
	}
	fl := fields[s.Selected]
	switch fl.Kind {
	case "toggle":
		want := delta > 0
		if fl.Bool == want {
			return m
		}
		fl.Bool = want
	case "choice":
		if !cycleChoice(&fl, delta) {
			return m
		}
	default:
		return m
	}
	if err := s.Apply(fl); err != nil {
		m.Status = err.Error()
		return m
	}
	s.Dirty = true
	m.Status = "updated " + fl.Label + " (press w to save)"
	s.rebuild()
	return m
}

func (m Model) runSettingsAction(key string) (Model, []Effect) {
	switch key {
	case "op.add":
		m.Form = newAddProjectForm()
		return m, nil
	case "op.scan":
		m.Form = newScanForm()
		return m, nil
	case "op.init":
		path := ""
		if row, ok := m.SelectedProject(); ok {
			path = row.Path
		} else if m.Settings != nil {
			path = m.Settings.Path
		}
		m.Form = newInitForm(path)
		return m, nil
	case "op.release":
		if row, ok := m.SelectedProject(); ok {
			m.Screen = ScreenDashboard
			m.Form = newReleaseForm(row)
			return m, nil
		}
		m.Status = "no project selected"
	case "op.attach":
		if row, ok := m.SelectedProject(); ok {
			var formats []string
			if m.Settings != nil && m.Settings.Project != nil {
				formats = m.Settings.Project.Package.EffectiveFormats()
			}
			m.Screen = ScreenDashboard
			m.Form = newAttachForm(row, formats)
			return m, nil
		}
		m.Status = "no project selected"
	case "op.verify":
		if row, ok := m.SelectedProject(); ok {
			if m.Job != nil && m.Job.Running {
				m.Status = "job running: wait for it to finish"
				return m, nil
			}
			m.Screen = ScreenDashboard
			m.Form = newVerifyForm(row)
			return m, nil
		}
		m.Status = "no project selected"
	case "op.version":
		if row, ok := m.SelectedProject(); ok {
			m.Form = newVersionForm(row)
			return m, nil
		}
		m.Status = "no project selected"
	case "op.history":
		return m, []Effect{OpenHistory{}}
	case "op.doctor":
		m.Screen = ScreenDoctor
		return m, []Effect{RefreshDoctor{}}
	case "op.refresh":
		m.Status = "refreshing fleet..."
		return m, []Effect{Refresh{}}
	case "op.update_check":
		m.Status = "checking for ship updates..."
		return m, []Effect{CheckUpdate{}}
	case "op.update_install":
		if m.UpdateBusy {
			m.Status = "update already in progress"
			return m, nil
		}
		m.UpdateBusy = true
		m.Status = "installing ship update..."
		return m, []Effect{InstallUpdate{}}
	case "op.update_rollback":
		if m.UpdateBusy {
			m.Status = "update already in progress"
			return m, nil
		}
		m.UpdateBusy = true
		m.Status = "rolling back ship update..."
		return m, []Effect{RollbackUpdate{}}
	case "op.onboard":
		if m.Onboard.Done {
			m.Status = "already onboarded"
			return m, nil
		}
		m.OnboardBusy = true
		m.Status = "creating signing key and global config..."
		return m, []Effect{RunOnboard{}}
	}
	return m, nil
}

func (m Model) updateJob(msg JobEventMsg) (Model, []Effect) {
	if m.Job == nil {
		return m, nil
	}
	switch msg.Kind {
	case "log":
		m.appendLog(msg.Line)
		if m.Run != nil {
			m.Run.Apply(msg.Line)
		}
	case "step":
		m.Job.Step = msg.Line
		m.appendLog(msg.Line)
		if m.Run != nil {
			m.Run.Apply(msg.Line)
		}
	case "done":
		m.Job.Running = false
		m.Job.Err = msg.Err
		if m.Run != nil {
			m.Run.Done = true
			m.Run.Err = msg.Err
			m.Run.Finished = time.Now()
		}
		if msg.Err != nil {
			errText := msg.Err.Error()
			m.appendLog(m.Job.Kind + " failed: " + errText)
			m.Status = m.Job.Kind + " failed: " + firstLine(errText)
		} else {
			m.Status = m.Job.Kind + " finished: " + m.Job.Project
		}
		return m, []Effect{Refresh{}}
	}
	return m, nil
}
