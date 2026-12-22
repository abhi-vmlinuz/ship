package tui

import (
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/doctor"
	"github.com/abhi-vmlinuz/ship/internal/onboard"
	upd "github.com/abhi-vmlinuz/ship/internal/update"
)

func key(r rune) KeyMsg { return KeyMsg{Type: KeyRune, Rune: r} }

func withProjects(names ...string) Model {
	m := New()
	for _, n := range names {
		m.Projects = append(m.Projects, ProjectRow{Name: n, Path: "/p/" + n, Latest: "v0.1.0", NextTag: "v0.1.1", Targets: []string{"linux/amd64", "linux/arm64"}})
	}
	return m
}

func fieldIndex(t *testing.T, f *Form, key string) int {
	t.Helper()
	for i, fl := range f.Fields {
		if fl.Key == key {
			return i
		}
	}
	t.Fatalf("no field %q", key)
	return -1
}

func TestNavigation(t *testing.T) {
	m := withProjects("a", "b", "c")
	m, _ = m.Update(key('j'))
	if m.Selected != 1 {
		t.Fatalf("selected = %d", m.Selected)
	}
	m, _ = m.Update(KeyMsg{Type: KeyDown})
	if m.Selected != 2 {
		t.Fatalf("selected = %d", m.Selected)
	}
	m, _ = m.Update(key('j'))
	if m.Selected != 2 {
		t.Fatalf("should clamp at the bottom, got %d", m.Selected)
	}
	m, _ = m.Update(key('g'))
	if m.Selected != 0 {
		t.Fatalf("selected = %d", m.Selected)
	}
	m, _ = m.Update(key('G'))
	if m.Selected != 2 {
		t.Fatalf("selected = %d", m.Selected)
	}
}

func TestFilter(t *testing.T) {
	m := withProjects("alpha", "beta", "alpine")
	m, _ = m.Update(key('/'))
	if !m.Filtering {
		t.Fatal("not filtering")
	}
	m, _ = m.Update(key('a'))
	m, _ = m.Update(key('l'))
	if got := m.FilteredProjects(); len(got) != 2 {
		t.Fatalf("filtered = %v", got)
	}
	m, _ = m.Update(key('q'))
	if m.Quit {
		t.Fatal("q must type into the active filter, not quit")
	}
	if m.Filter != "alq" {
		t.Fatalf("filter = %q", m.Filter)
	}
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Filtering {
		t.Fatal("still filtering")
	}
	m.Filtering = true
	m, _ = m.Update(KeyMsg{Type: KeyEsc})
	if m.Filter != "" {
		t.Fatalf("filter = %q after esc", m.Filter)
	}
}

func TestJobEvents(t *testing.T) {
	m := withProjects("x")
	m.Job = &Job{Kind: "release", Project: "x", Running: true}
	m, _ = m.Update(JobEventMsg{Kind: "step", Line: "[3/7] build"})
	if m.Job.Step != "[3/7] build" {
		t.Fatalf("step = %q", m.Job.Step)
	}
	m, _ = m.Update(JobEventMsg{Kind: "log", Line: "built tq for linux/amd64"})
	if len(m.Log) != 2 || m.Log[0] != "[3/7] build" || m.Log[1] != "built tq for linux/amd64" {
		t.Fatalf("log = %v", m.Log)
	}
	m, effects := m.Update(JobEventMsg{Kind: "done", Err: nil})
	if m.Job.Running {
		t.Fatal("job still running")
	}
	if len(effects) != 1 {
		t.Fatalf("want a refresh effect, got %+v", effects)
	}
}

func TestQuitRefusedWhileJobRuns(t *testing.T) {
	m := withProjects("x")
	m.Job = &Job{Kind: "release", Running: true}
	m, _ = m.Update(key('q'))
	if m.Quit {
		t.Fatal("quit allowed while a job runs")
	}
	if m.Status == "" {
		t.Fatal("no status explaining the refusal")
	}
	m, _ = m.Update(KeyMsg{Type: KeyCtrlC})
	if !m.Quit {
		t.Fatal("ctrl-c must quit")
	}
}

func TestScreens(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('?'))
	if m.Screen != ScreenHelp {
		t.Fatalf("screen = %v", m.Screen)
	}
	m, _ = m.Update(KeyMsg{Type: KeyEsc})
	if m.Screen != ScreenDashboard {
		t.Fatalf("screen = %v", m.Screen)
	}
	m, _ = m.Update(key('l'))
	if m.Screen != ScreenLog {
		t.Fatalf("screen = %v", m.Screen)
	}
	m.Log = []string{"a", "b", "c"}
	m, _ = m.Update(key('k'))
	if m.LogScroll != 0 {
		t.Fatalf("scroll = %d", m.LogScroll)
	}
	m, _ = m.Update(KeyMsg{Type: KeyEsc})
	if m.Screen != ScreenDashboard {
		t.Fatalf("screen = %v", m.Screen)
	}
}

func TestTickRequestsRefresh(t *testing.T) {
	m := New()
	m, effects := m.Update(TickMsg{})
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	if _, ok := effects[0].(Refresh); !ok {
		t.Fatalf("effect = %T", effects[0])
	}
	m.Job = &Job{Running: true}
	if _, effects := m.Update(TickMsg{}); len(effects) != 0 {
		t.Fatalf("refresh while a job runs: %+v", effects)
	}
}

func TestRefreshClampsSelection(t *testing.T) {
	m := withProjects("a", "b", "c")
	m.Selected = 2
	m, _ = m.Update(RefreshMsg{Projects: []ProjectRow{{Name: "only"}}})
	if m.Selected != 0 {
		t.Fatalf("selected = %d", m.Selected)
	}
}

func TestReleaseFormHasEveryOption(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	if m.Form == nil {
		t.Fatal("no form")
	}
	for _, k := range []string{"bump", "tag", "pre", "stable", "targets", "formats", "asset", "draft", "retag", "dry-run", "resume", "publish-only", "no-commit", "notes"} {
		fieldIndex(t, m.Form, k)
	}
}

func TestReleaseFormStartsJobWithOptions(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	idx := fieldIndex(t, m.Form, "draft")
	for i := 0; i < idx; i++ {
		m, _ = m.Update(key('j'))
	}
	m, _ = m.Update(key(' '))
	m, effects := m.Update(key('R'))
	if m.Form != nil {
		t.Fatal("form should close")
	}
	if m.Run == nil {
		t.Fatalf("run = %+v", m.Run)
	}
	spec := effects[0].(StartJob).Spec
	if !spec.Draft || spec.Bump != "patch" {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestReleaseFormBumpChoice(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	m, _ = m.Update(key(' '))
	if got := m.Form.Fields[0].Value; got != "minor" {
		t.Fatalf("bump = %q", got)
	}
	m, _ = m.Update(key(' '))
	if got := m.Form.Fields[0].Value; got != "major" {
		t.Fatalf("bump = %q", got)
	}
	m, _ = m.Update(key(' '))
	if got := m.Form.Fields[0].Value; got != "patch" {
		t.Fatalf("bump = %q", got)
	}
	m, effects := m.Update(key('R'))
	if spec := effects[0].(StartJob).Spec; spec.Bump != "patch" {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestReleaseFormCancel(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	m, effects := m.Update(KeyMsg{Type: KeyEsc})
	if m.Form != nil || len(effects) != 0 || m.Job != nil {
		t.Fatalf("form=%+v effects=%+v job=%+v", m.Form, effects, m.Job)
	}
}

func TestReleaseFormTextEditing(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	idx := fieldIndex(t, m.Form, "tag")
	for i := 0; i < idx; i++ {
		m, _ = m.Update(key('j'))
	}
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if !m.Form.Editing {
		t.Fatal("not editing")
	}
	m, _ = m.Update(key('v'))
	m, _ = m.Update(key('9'))
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Form.Editing || m.Form.Fields[idx].Value != "v9" {
		t.Fatalf("value = %q editing = %v", m.Form.Fields[idx].Value, m.Form.Editing)
	}
	m, effects := m.Update(key('R'))
	if spec := effects[0].(StartJob).Spec; spec.Tag != "v9" {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestRunViewTracksSteps(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	m, _ = m.Update(key('R'))
	for _, line := range []string{
		"[1/7] preflight",
		"[1/7] preflight ok (12ms)",
		"[2/7] bump",
		"built x for linux/amd64",
		"packaged x_0.1.1_linux_amd64.tar.gz",
		"[2/7] bump failed: dirty tree",
	} {
		m, _ = m.Update(JobEventMsg{Kind: "log", Line: line})
	}
	steps := map[string]StepRow{}
	for _, s := range m.Run.Steps {
		steps[s.Name] = s
	}
	if steps["preflight"].Status != "ok" {
		t.Fatalf("preflight = %+v", steps["preflight"])
	}
	if steps["bump"].Status != "failed" || !strings.Contains(steps["bump"].Detail, "dirty") {
		t.Fatalf("bump = %+v", steps["bump"])
	}
	if m.Run.Targets[0].Status != "ok" || m.Run.Targets[0].Artifact != "x" {
		t.Fatalf("targets = %+v", m.Run.Targets)
	}
	if len(m.Run.Artifacts) != 1 || m.Run.Artifacts[0] != "x_0.1.1_linux_amd64.tar.gz" {
		t.Fatalf("artifacts = %+v", m.Run.Artifacts)
	}
	m, _ = m.Update(JobEventMsg{Kind: "done", Err: nil})
	if !m.Run.Done {
		t.Fatal("run not marked done")
	}
}

func TestAbortWhileJobRuns(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	m, _ = m.Update(key('R'))
	if m.Job == nil || !m.Job.Running {
		t.Fatal("job should be running")
	}
	m, effects := m.Update(key('x'))
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	if _, ok := effects[0].(Abort); !ok {
		t.Fatalf("effect = %T", effects[0])
	}
}

func TestRefreshSeedsReleaseViewWhenIdle(t *testing.T) {
	m := withProjects("x")
	seeded := NewRunView("x", "v0.1.0", []string{"linux/amd64"}, nil)
	seeded.Steps[0].Status = "ok"
	m, _ = m.Update(RefreshMsg{Projects: m.Projects, Run: seeded})
	if m.Run == nil || m.Run.Steps[0].Status != "ok" {
		t.Fatalf("run = %+v", m.Run)
	}
	// a running job owns the panes
	m.Job = &Job{Kind: "release", Running: true}
	other := NewRunView("x", "v0.2.0", nil, nil)
	m, _ = m.Update(RefreshMsg{Projects: m.Projects, Run: other})
	if m.Run.Tag != "v0.1.0" {
		t.Fatalf("live run overwritten: %+v", m.Run)
	}
}

func TestVersionForm(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('V'))
	if m.Form == nil || m.Form.Action != "version" {
		t.Fatalf("form = %+v", m.Form)
	}
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	m, _ = m.Update(key('1'))
	m, _ = m.Update(key('.'))
	m, _ = m.Update(key('2'))
	m, _ = m.Update(key('.'))
	m, _ = m.Update(key('3'))
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	m, effects := m.Update(key('R'))
	if m.Form != nil {
		t.Fatal("form should close")
	}
	if m.Screen != ScreenDashboard {
		t.Fatalf("version runs in the background, screen = %v", m.Screen)
	}
	spec := effects[0].(StartJob).Spec
	if spec.Kind != "version" || spec.Tag != "1.2.3" {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestDoctorScreen(t *testing.T) {
	m := New()
	m, effects := m.Update(key('d'))
	if m.Screen != ScreenDoctor || len(effects) != 1 {
		t.Fatalf("screen = %v effects = %+v", m.Screen, effects)
	}
	if _, ok := effects[0].(RefreshDoctor); !ok {
		t.Fatalf("effect = %T", effects[0])
	}
	m, _ = m.Update(DoctorMsg{Checks: []doctor.Check{{Check: "git", Status: "ok"}}})
	if len(m.Doctor) != 1 {
		t.Fatalf("doctor = %+v", m.Doctor)
	}
	m, _ = m.Update(KeyMsg{Type: KeyEsc})
	if m.Screen != ScreenDashboard {
		t.Fatalf("screen = %v", m.Screen)
	}
}

func TestSettingsScreen(t *testing.T) {
	m := New()
	g := config.DefaultGlobal()
	m, _ = m.Update(SettingsMsg{Global: g, Path: "/p/x"})
	if m.Settings == nil {
		t.Fatal("no settings")
	}
	idx := fieldIndex(t, &Form{Fields: m.Settings.Fields}, "global.concurrency")
	for i := 0; i < idx; i++ {
		m, _ = m.Update(key('j'))
	}
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if !m.Settings.Editing {
		t.Fatal("not editing")
	}
	m, _ = m.Update(KeyMsg{Type: KeyBackspace})
	for _, r := range "8" {
		m, _ = m.Update(key(r))
	}
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Settings.Global.Build.Concurrency != 8 {
		t.Fatalf("global = %+v", m.Settings.Global)
	}
	if !m.Settings.Dirty {
		t.Fatal("expected Dirty true after edit")
	}
	m, effects := m.Update(key('w'))
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	save, ok := effects[0].(SaveSettings)
	if !ok || save.Global.Build.Concurrency != 8 {
		t.Fatalf("effect = %+v", effects[0])
	}
	m, _ = m.Update(KeyMsg{Type: KeyEsc})
	if m.Settings.FocusRight {
		t.Fatal("first esc should move focus to sidebar")
	}
	m, _ = m.Update(KeyMsg{Type: KeyEsc})
	if m.Screen != ScreenDashboard {
		t.Fatalf("screen = %v", m.Screen)
	}
}

func TestNotesMsg(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	m, _ = m.Update(key('R'))
	m, _ = m.Update(NotesMsg{Lines: []string{"## What changed", "- feat: x"}})
	if len(m.Run.Notes) != 2 {
		t.Fatalf("notes = %+v", m.Run.Notes)
	}
}

func TestSettingsUpdatePreferences(t *testing.T) {
	m := sized(New(), 120, 36)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), nil, "")
	m.Settings.Category = 1 // Update
	m.Settings.FocusRight = true
	m.Settings.Selected = 0 // Automatic Update Checks
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if !m.Settings.Global.Update.AutoCheck {
		t.Fatal("auto check toggle did not turn on")
	}
	m.Settings.Selected = 1 // Check Interval
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if got := m.Settings.Global.Update.CheckInterval; got != "weekly" {
		t.Fatalf("interval = %q, want weekly after cycling hourly->daily->weekly", got)
	}
	m.Settings.Selected = 2 // Channel
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if got := m.Settings.Global.Update.Channel; got != "beta" {
		t.Fatalf("channel = %q", got)
	}
	m.Settings.Selected = 3 // Check Now action
	_, effects := m.Update(KeyMsg{Type: KeyEnter})
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	if _, ok := effects[0].(CheckUpdate); !ok {
		t.Fatalf("effect = %T", effects[0])
	}

	m, _ = m.Update(UpdateCheckMsg{Result: upd.CheckResult{CheckedAt: "2026-12-21T12:00:00Z", Current: "0.1.3", Latest: "v0.1.4", Available: true}})
	if !strings.Contains(m.Settings.UpdateInfo.Latest, "0.1.4") {
		t.Fatalf("settings status not refreshed: %+v", m.Settings.UpdateInfo)
	}
	if !strings.Contains(m.Status, "update available") {
		t.Fatalf("status = %q", m.Status)
	}
}

func TestReleaseFormTargetsAndFormatsPickers(t *testing.T) {
	m := withProjects("x")
	m.Projects[0].Targets = []string{"linux/amd64", "linux/arm64"}
	m.Projects[0].Formats = []string{"tar.gz"}
	m, _ = m.Update(key('r'))
	idx := fieldIndex(t, m.Form, "targets")
	for i := 0; i < idx; i++ {
		m, _ = m.Update(key('j'))
	}
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Form.Picker == nil || m.Form.Picker.FieldKey != "targets" {
		t.Fatalf("targets picker = %+v", m.Form.Picker)
	}
	// Move to linux/arm64 and deselect it, leaving linux/amd64.
	m, _ = m.Update(key('j'))
	m, _ = m.Update(key(' '))
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Form.Picker != nil {
		t.Fatal("picker should close after apply")
	}
	if got := m.Form.Fields[idx].Value; got != "linux/amd64" {
		t.Fatalf("targets = %q", got)
	}

	fidx := fieldIndex(t, m.Form, "formats")
	m.Form.Selected = fidx
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Form.Picker == nil || m.Form.Picker.FieldKey != "formats" {
		t.Fatalf("formats picker = %+v", m.Form.Picker)
	}
	// Add deb beside the locked tar.gz.
	m, _ = m.Update(key('j'))
	m, _ = m.Update(key(' '))
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	spec := m.Form.Spec()
	if spec.Targets != "linux/amd64" || spec.Formats != "tar.gz,deb" {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestSettingsTargetsPickersAndValidation(t *testing.T) {
	g := config.DefaultGlobal()
	p := &config.Project{Name: "rxlsx-viewer", Build: config.ProjectBuild{
		Adapter: "rust", Targets: []string{"linux/amd64", "linux/arm64"},
	}}
	m := sized(New(), 120, 36)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(g, p, "/p/rxlsx-viewer")
	m.Settings.Category = 3 // Project
	m.Settings.FocusRight = true
	m.Settings.Selected = 4 // Project Targets
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Settings.Picker == nil || m.Settings.Picker.FieldKey != "project.targets" {
		t.Fatalf("project targets picker = %+v", m.Settings.Picker)
	}
	m, _ = m.Update(key('j'))
	m, _ = m.Update(key(' '))
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if got := strings.Join(m.Settings.Project.Build.Targets, ","); got != "linux/amd64" {
		t.Fatalf("project targets = %q", got)
	}
	if !m.Settings.Dirty {
		t.Fatal("expected dirty settings after target edit")
	}

	// Global targets use the same dropdown and validate values.
	if err := m.Settings.Apply(Field{Key: "global.targets", Value: "linux/arm64"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m.Settings.Global.Build.Targets, ","); got != "linux/arm64" {
		t.Fatalf("global targets = %q", got)
	}
	if err := m.Settings.Apply(Field{Key: "project.targets", Value: ""}); err == nil {
		t.Fatal("empty targets should be rejected")
	}
	if err := m.Settings.Apply(Field{Key: "project.targets", Value: "linux"}); err == nil {
		t.Fatal("malformed target should be rejected")
	}
}

func TestSettingsGlobalTargetsDropdown(t *testing.T) {
	m := sized(New(), 120, 36)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), nil, "")
	m.Settings.FocusRight = true
	m.Settings.Selected = 0 // Default Build Targets
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Settings.Picker == nil || m.Settings.Picker.FieldKey != "global.targets" {
		t.Fatalf("global targets picker = %+v", m.Settings.Picker)
	}
	out := plain(m.View())
	if !strings.Contains(out, "SELECT DEFAULT BUILD TARGETS") {
		t.Fatalf("missing targets picker:\n%s", out)
	}
}

func TestOnboardingScreenFlow(t *testing.T) {
	m := sized(New(), 100, 30)
	m.Screen = ScreenOnboard
	m.Onboard = onboard.State{ConfigPath: "/c/config.toml", KeyPath: "/c/minisign.key", PublicKeyPath: "/c/minisign.pub"}
	m, effects := m.Update(KeyMsg{Type: KeyEnter})
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	if _, ok := effects[0].(RunOnboard); !ok || !m.OnboardBusy {
		t.Fatalf("effect = %T busy=%v", effects, m.OnboardBusy)
	}
	m, effects = m.Update(OnboardMsg{Result: onboard.Result{Created: true, Message: "onboarded ship", State: onboard.State{Done: true}}})
	if m.Screen != ScreenDashboard || m.OnboardBusy {
		t.Fatalf("screen=%v busy=%v", m.Screen, m.OnboardBusy)
	}
	if len(effects) != 1 {
		t.Fatalf("expected refresh after onboarding, got %+v", effects)
	}
	if _, ok := effects[0].(Refresh); !ok {
		t.Fatalf("effect = %T", effects[0])
	}
	if !strings.Contains(m.Status, "onboarded") {
		t.Fatalf("status = %q", m.Status)
	}
}

func TestOnboardingFailureStaysOnScreen(t *testing.T) {
	m := New()
	m.Screen = ScreenOnboard
	m.OnboardBusy = true
	m, effects := m.Update(OnboardMsg{Err: errString("minisign missing")})
	if m.Screen != ScreenOnboard || m.OnboardBusy || len(effects) != 0 {
		t.Fatalf("screen=%v busy=%v effects=%+v", m.Screen, m.OnboardBusy, effects)
	}
	if !strings.Contains(m.OnboardErr, "minisign missing") {
		t.Fatalf("onboard error = %q", m.OnboardErr)
	}
}

func TestSettingsOnboardingActionOnlyWhenNeeded(t *testing.T) {
	s := NewSettings(config.DefaultGlobal(), nil, "")
	s.Onboard = onboard.State{Done: true}
	s.rebuild()
	for _, f := range s.Fields {
		if f.Key == "op.onboard" {
			t.Fatal("onboarding action must be hidden once complete")
		}
	}
	s.Onboard = onboard.State{Done: false, Detail: "no signing key configured"}
	s.rebuild()
	idx := fieldIndex(t, &Form{Fields: s.Fields}, "op.onboard")
	if idx < 0 {
		t.Fatal("onboarding action missing when setup is needed")
	}
}

func TestSettingsUpdateInstallAndRollbackActions(t *testing.T) {
	m := sized(New(), 120, 36)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), nil, "")
	m.Settings.Category = 1 // Update
	m.Settings.FocusRight = true
	find := func(key string) int {
		for i, f := range m.Settings.CategoryFields() {
			if f.Key == key {
				return i
			}
		}
		t.Fatalf("field %q not found", key)
		return -1
	}

	m.Settings.Selected = find("op.update_install")
	m, effects := m.Update(KeyMsg{Type: KeyEnter})
	if len(effects) != 1 {
		t.Fatalf("install effects = %+v", effects)
	}
	if _, ok := effects[0].(InstallUpdate); !ok || !m.UpdateBusy {
		t.Fatalf("install effect = %T busy=%v", effects, m.UpdateBusy)
	}
	m, _ = m.Update(UpdateInstallMsg{Action: "install", Result: upd.InstallResult{
		Updated: true, To: "v0.2.0", Message: "updated /tmp/ship from 0.1.3 to v0.2.0",
	}})
	if m.UpdateBusy || m.UpdateInfo.Available || !strings.Contains(m.Status, "restart ship") {
		t.Fatalf("after install: busy=%v info=%+v status=%q", m.UpdateBusy, m.UpdateInfo, m.Status)
	}
	if m.Settings.UpdateInfo.Available {
		t.Fatal("settings status kept update available after install")
	}

	m.Settings.Selected = find("op.update_rollback")
	m, effects = m.Update(KeyMsg{Type: KeyEnter})
	if len(effects) != 1 {
		t.Fatalf("rollback effects = %+v", effects)
	}
	if _, ok := effects[0].(RollbackUpdate); !ok || !m.UpdateBusy {
		t.Fatalf("rollback effect = %T busy=%v", effects, m.UpdateBusy)
	}
	m, _ = m.Update(UpdateInstallMsg{Action: "rollback", Result: upd.InstallResult{Updated: true, Message: "rolled back /tmp/ship"}})
	if m.UpdateBusy || !strings.Contains(m.Status, "restart ship") {
		t.Fatalf("after rollback: busy=%v status=%q", m.UpdateBusy, m.Status)
	}
}

func TestRetagToggleShowsAndTargetsLatestTag(t *testing.T) {
	m := sized(withProjects("ship"), 120, 36)
	m.Projects[0].Latest = "v0.1.4"
	m.Projects[0].NextTag = "v0.1.5"
	m, _ = m.Update(key('r'))
	if out := plain(m.View()); !strings.Contains(out, "(auto: v0.1.5)") {
		t.Fatalf("release form should show the derived tag:\n%s", out)
	}
	m.Form.Selected = fieldIndex(t, m.Form, "retag")
	m, _ = m.Update(key(' '))
	tag := m.Form.Fields[fieldIndex(t, m.Form, "tag")].Value
	if tag != "v0.1.4" {
		t.Fatalf("retag toggle should target latest tag v0.1.4, got %q", tag)
	}
	if out := plain(m.View()); !strings.Contains(out, "v0.1.4") {
		t.Fatalf("release form should show retag tag:\n%s", out)
	}
	m, effects := m.Update(key('R'))
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	spec := effects[0].(StartJob).Spec
	if !spec.Retag || spec.Tag != "v0.1.4" {
		t.Fatalf("spec = %+v, want retag of v0.1.4", spec)
	}
}

func TestRunViewAppliesSkippedStep(t *testing.T) {
	r := NewRunView("ship", "v0.1.4", []string{"linux/amd64"}, nil)
	r.Apply("[2/7] bump")
	r.Apply("[2/7] bump skipped (already at 0.1.4)")
	if r.Steps[1].Status != "skipped" || r.Steps[1].Detail != "already at 0.1.4" {
		t.Fatalf("step = %+v", r.Steps[1])
	}
	m := sized(withProjects("ship"), 120, 32)
	m.Run = r
	out := plain(m.View())
	if !strings.Contains(out, "skipped") {
		t.Fatalf("rendered view missing skipped status:\n%s", out)
	}
	if got := runProgress(r); got != "1/7" {
		t.Fatalf("runProgress = %q, want 1/7 (skipped counts as resolved)", got)
	}
}

func TestReleaseFormStableDropsPrereleasePreviewAndRestores(t *testing.T) {
	m := sized(withProjects("nexus"), 120, 40)
	m.Projects[0] = ProjectRow{
		Name: "nexus", Path: "/p/nexus", Latest: "v0.1.2-beta.2", NextTag: "v0.1.2-beta.3",
		Prerelease: "beta", Targets: []string{"linux/amd64"}, Formats: []string{"tar.gz"}, Asset: "flat",
	}
	m, _ = m.Update(key('r'))
	tagField := func() Field { return m.Form.Fields[fieldIndex(t, m.Form, "tag")] }
	preField := func() Field { return m.Form.Fields[fieldIndex(t, m.Form, "pre")] }
	if got := tagField().Placeholder; got != "(auto: v0.1.2-beta.3)" {
		t.Fatalf("initial tag preview = %q", got)
	}
	if out := plain(m.View()); !strings.Contains(out, "[ patch v ]") || !strings.Contains(out, "v0.1.2-beta.3") {
		t.Fatalf("release form missing dropdown/preview:\n%s", out)
	}

	m.Form.Selected = fieldIndex(t, m.Form, "stable")
	m, _ = m.Update(KeyMsg{Type: KeyRight})
	if !m.Form.Fields[fieldIndex(t, m.Form, "stable")].Bool {
		t.Fatal("right arrow did not enable stable")
	}
	if got := preField().Value; got != "" {
		t.Fatalf("stable should clear prerelease id, got %q", got)
	}
	if got := tagField().Placeholder; got != "(auto: v0.1.2)" {
		t.Fatalf("stable tag preview = %q, want final tag", got)
	}
	if out := plain(m.View()); !strings.Contains(out, "(auto: v0.1.2)") {
		t.Fatalf("form did not show final tag preview:\n%s", out)
	}

	m, _ = m.Update(KeyMsg{Type: KeyLeft})
	if m.Form.Fields[fieldIndex(t, m.Form, "stable")].Bool {
		t.Fatal("left arrow did not disable stable")
	}
	if got := preField().Value; got != "beta" {
		t.Fatalf("disabling stable should restore prerelease id, got %q", got)
	}
	if got := tagField().Placeholder; got != "(auto: v0.1.2-beta.3)" {
		t.Fatalf("restored tag preview = %q", got)
	}
}

func TestReleaseFormArrowsAndChoiceDropdown(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	m.Form.Selected = fieldIndex(t, m.Form, "bump")
	m, _ = m.Update(KeyMsg{Type: KeyRight})
	if got := m.Form.Fields[m.Form.Selected].Value; got != "minor" {
		t.Fatalf("right arrow bump = %q", got)
	}
	m, _ = m.Update(KeyMsg{Type: KeyLeft})
	if got := m.Form.Fields[m.Form.Selected].Value; got != "patch" {
		t.Fatalf("left arrow bump = %q", got)
	}

	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Form.Picker == nil || m.Form.Picker.FieldKey != "bump" || m.Form.Picker.Multi || len(m.Form.Picker.Options) != 3 {
		t.Fatalf("bump picker = %+v", m.Form.Picker)
	}
	if out := plain(m.View()); !strings.Contains(out, "SELECT BUMP") || !strings.Contains(out, "( ) minor") {
		t.Fatalf("choice picker not rendered:\n%s", out)
	}
	m, _ = m.Update(KeyMsg{Type: KeyDown})
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Form.Picker != nil || m.Form.Fields[m.Form.Selected].Value != "minor" {
		t.Fatalf("picker result = %+v", m.Form.Fields[m.Form.Selected])
	}

	m.Form.Selected = fieldIndex(t, m.Form, "draft")
	m, _ = m.Update(KeyMsg{Type: KeyRight})
	if !m.Form.Fields[m.Form.Selected].Bool {
		t.Fatal("right arrow did not toggle draft on")
	}
	m, _ = m.Update(KeyMsg{Type: KeyLeft})
	if m.Form.Fields[m.Form.Selected].Bool {
		t.Fatal("left arrow did not toggle draft off")
	}
}

func TestSettingsArrowKeysChangeChoices(t *testing.T) {
	m := sized(New(), 120, 36)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), nil, "")
	m.Settings.Category = 1 // Update
	m.Settings.FocusRight = true

	m.Settings.Selected = 0
	m, _ = m.Update(KeyMsg{Type: KeyRight})
	if !m.Settings.Global.Update.AutoCheck {
		t.Fatal("right arrow did not enable auto_check")
	}
	m, _ = m.Update(KeyMsg{Type: KeyLeft})
	if m.Settings.Global.Update.AutoCheck {
		t.Fatal("left arrow did not disable auto_check")
	}

	m.Settings.Selected = 1 // hourly/daily/weekly, default daily
	m, _ = m.Update(KeyMsg{Type: KeyRight})
	if got := m.Settings.Global.Update.CheckInterval; got != "weekly" {
		t.Fatalf("right arrow interval = %q", got)
	}
	m, _ = m.Update(KeyMsg{Type: KeyLeft})
	if got := m.Settings.Global.Update.CheckInterval; got != "daily" {
		t.Fatalf("left arrow interval = %q", got)
	}
	if !m.Settings.Dirty {
		t.Fatal("settings should be dirty after arrow changes")
	}
}

func TestRetagToggleOffClearsAutoTagAndStableRestoresCustomPre(t *testing.T) {
	m := withProjects("ship")
	m.Projects[0].Latest = "v0.1.4"
	m.Projects[0].NextTag = "v0.1.5"
	m, _ = m.Update(key('r'))
	tag := func() Field { return m.Form.Fields[fieldIndex(t, m.Form, "tag")] }
	m.Form.Selected = fieldIndex(t, m.Form, "retag")
	m, _ = m.Update(key(' '))
	if tag().Value != "v0.1.4" {
		t.Fatalf("retag fill = %q", tag().Value)
	}
	m, _ = m.Update(key(' '))
	if tag().Value != "" {
		t.Fatalf("toggling retag off should clear auto-filled tag, got %q", tag().Value)
	}

	m.Form.Fields[fieldIndex(t, m.Form, "pre")].Value = "rc"
	m.Form.Selected = fieldIndex(t, m.Form, "stable")
	m, _ = m.Update(key(' '))
	if m.Form.Fields[fieldIndex(t, m.Form, "pre")].Value != "" {
		t.Fatal("stable should clear custom pre")
	}
	m, _ = m.Update(key(' '))
	if got := m.Form.Fields[fieldIndex(t, m.Form, "pre")].Value; got != "rc" {
		t.Fatalf("stable off should restore custom pre, got %q", got)
	}
}

func TestSeedFormatsAddsQueuedPackageRowsOnce(t *testing.T) {
	r := NewRunViewWith("ship", "v0.1.4", []string{"linux/amd64", "linux/arm64"}, nil, "flat", nil)
	r.Formats = []string{"tar.gz", "deb", "rpm"}
	r.SeedFormats([]string{"linux/amd64", "linux/arm64"})
	r.SeedFormats([]string{"linux/amd64", "linux/arm64"}) // idempotent
	counts := map[string]int{}
	for _, tg := range r.Targets {
		counts[tg.Name]++
	}
	for _, want := range []string{"linux/amd64", "linux/arm64", "amd64/deb", "amd64/rpm", "arm64/deb", "arm64/rpm"} {
		if counts[want] != 1 {
			t.Fatalf("target %q count = %d (targets: %+v)", want, counts[want], r.Targets)
		}
	}
	if counts["amd64/tar.gz"] != 0 {
		t.Fatalf("tar.gz must not add a duplicate row: %+v", r.Targets)
	}
}

func TestInitFormPassesFormats(t *testing.T) {
	m := New()
	m.Form = newInitForm(t.TempDir())
	m.Form.Fields[fieldIndex(t, m.Form, "formats")].Value = "deb,rpm"
	m, effects := m.Update(key('R'))
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	eff, ok := effects[0].(InitProject)
	if !ok || eff.Formats != "deb,rpm" {
		t.Fatalf("effect = %+v", effects[0])
	}
}

func TestAttachFormUsesTagAndFormatDropdowns(t *testing.T) {
	m := sized(withProjects("ship"), 120, 36)
	m.Projects[0] = ProjectRow{
		Name: "ship", Path: "/p/ship", Latest: "v0.1.4",
		Tags:    []string{"v0.1.2", "v0.1.4", "v0.1.3-beta.1", "v0.1.3"},
		Targets: []string{"linux/amd64"}, Formats: []string{"tar.gz", "deb", "rpm", "xbps"},
	}
	m, _ = m.Update(key('a'))
	tagField := m.Form.Fields[fieldIndex(t, m.Form, "tag")]
	if tagField.Kind != "choice" || tagField.Value != "v0.1.4" {
		t.Fatalf("tag field = %+v", tagField)
	}
	wantTags := "v0.1.4,v0.1.3,v0.1.3-beta.1,v0.1.2"
	if got := strings.Join(tagField.Options, ","); got != wantTags {
		t.Fatalf("tag options = %q, want %q", got, wantTags)
	}
	formatsField := m.Form.Fields[fieldIndex(t, m.Form, "formats")]
	if formatsField.Kind != "multiselect" || formatsField.Value != "tar.gz,deb,rpm,xbps" {
		t.Fatalf("formats field = %+v", formatsField)
	}
	out := plain(m.View())
	for _, want := range []string{"[ v0.1.4 v ]", "[ tar.gz,deb,rpm,xbps v ]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("attach form missing dropdown %q:\n%s", want, out)
		}
	}

	// Left/Right cycles the tag choice, and Enter opens the tag picker.
	m, _ = m.Update(KeyMsg{Type: KeyRight})
	if got := m.Form.Fields[fieldIndex(t, m.Form, "tag")].Value; got != "v0.1.3" {
		t.Fatalf("right arrow tag = %q", got)
	}
	m, _ = m.Update(KeyMsg{Type: KeyLeft})
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Form.Picker == nil || m.Form.Picker.FieldKey != "tag" || m.Form.Picker.Multi {
		t.Fatalf("tag picker = %+v", m.Form.Picker)
	}
	m, _ = m.Update(KeyMsg{Type: KeyDown})
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if got := m.Form.Fields[fieldIndex(t, m.Form, "tag")].Value; got != "v0.1.3" {
		t.Fatalf("picker tag = %q", got)
	}

	// Formats opens a multi-select picker; deselecting deb updates the spec.
	m.Form.Selected = fieldIndex(t, m.Form, "formats")
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Form.Picker == nil || m.Form.Picker.FieldKey != "formats" || !m.Form.Picker.Multi {
		t.Fatalf("formats picker = %+v", m.Form.Picker)
	}
	m, _ = m.Update(key('j'))
	m, _ = m.Update(key(' '))
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	m, effects := m.Update(key('R'))
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	spec := effects[0].(StartJob).Spec
	if spec.Kind != "attach" || spec.Tag != "v0.1.3" || spec.Formats != "tar.gz,rpm,xbps" {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestSettingsArrowKeysSwitchPanesOnNonOptionFields(t *testing.T) {
	m := sized(New(), 120, 36)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), nil, "")
	m.Settings.Category = 0 // General
	m.Settings.FocusRight = true

	m.Settings.Selected = 1 // Build Concurrency (text)
	m, _ = m.Update(KeyMsg{Type: KeyLeft})
	if m.Settings.FocusRight {
		t.Fatal("left arrow on a text field should focus the category pane")
	}
	m, _ = m.Update(KeyMsg{Type: KeyRight})
	if !m.Settings.FocusRight {
		t.Fatal("right arrow from the category pane should focus settings")
	}

	m.Settings.Selected = 0 // Default Build Targets (multiselect)
	m, _ = m.Update(KeyMsg{Type: KeyLeft})
	if m.Settings.FocusRight {
		t.Fatal("left arrow on a multiselect field should focus the category pane")
	}

	// Choice/toggle fields keep Left/Right as value changes.
	m.Settings.Category = 1 // Update
	m.Settings.FocusRight = true
	m.Settings.Selected = 1 // Check Interval (choice)
	m, _ = m.Update(KeyMsg{Type: KeyRight})
	if !m.Settings.FocusRight || m.Settings.Global.Update.CheckInterval != "weekly" {
		t.Fatalf("choice right arrow: focus=%v interval=%q", m.Settings.FocusRight, m.Settings.Global.Update.CheckInterval)
	}
	m, _ = m.Update(KeyMsg{Type: KeyLeft})
	if !m.Settings.FocusRight || m.Settings.Global.Update.CheckInterval != "daily" {
		t.Fatalf("choice left arrow: focus=%v interval=%q", m.Settings.FocusRight, m.Settings.Global.Update.CheckInterval)
	}
}
