package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/onboard"
	upd "github.com/abhi-vmlinuz/ship/internal/update"
)

var ansiRE = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

func plain(s string) string { return ansiRE.ReplaceAllString(s, "") }

func sized(m Model, w, h int) Model { m.Width, m.Height = w, h; return m }

func checkLines(t *testing.T, out string, w, h int) []string {
	t.Helper()
	lines := strings.Split(plain(out), "\n")
	if len(lines) > h {
		t.Fatalf("got %d lines, want <= %d", len(lines), h)
	}
	for i, l := range lines {
		if n := len([]rune(l)); n > w {
			t.Fatalf("line %d is %d wide: %q", i, n, l)
		}
	}
	return lines
}

func TestDashboardLayout(t *testing.T) {
	m := sized(withProjects("alpha", "beta"), 80, 24)
	m.Version = "0.1.1"
	m.Detail = []string{"path /p/alpha", "branch main"}
	m.Log = []string{"[1/7] preflight ok"}
	out := m.View()
	lines := checkLines(t, out, 80, 24)
	// Body lines are laid out to exactly the terminal width, styled or not.
	for _, l := range lines[1 : len(lines)-1] {
		if got := len([]rune(l)); got != 80 {
			t.Fatalf("body line %d wide: %q", got, l)
		}
	}
	for _, want := range []string{"ship 0.1.1", "projects", "alpha", "beta", "path /p/alpha", "[1/7] preflight ok", "q quit"} {
		if !strings.Contains(plain(out), want) {
			t.Fatalf("missing %q in:\n%s", want, plain(out))
		}
	}
}

func TestDashboardMarksSelection(t *testing.T) {
	m := sized(withProjects("alpha", "beta"), 80, 24)
	m.Selected = 1
	lines := checkLines(t, m.View(), 80, 24)
	if !strings.Contains(strings.Join(lines, "\n"), "> beta") {
		t.Fatalf("selected row not marked:\n%s", strings.Join(lines, "\n"))
	}
	if strings.Contains(strings.Join(lines, "\n"), "> alpha") {
		t.Fatal("unselected row marked")
	}
}

func TestHeaderShowsJob(t *testing.T) {
	m := sized(withProjects("x"), 80, 24)
	m.Job = &Job{Kind: "release", Project: "x", Running: true, Step: "[3/7] build"}
	out := plain(m.View())
	if !strings.Contains(out, "release") || !strings.Contains(out, "[3/7] build") {
		t.Fatalf("header missing job: %s", out)
	}
}

func TestDashboardShowsNotesAndTargets(t *testing.T) {
	m := sized(withProjects("x"), 110, 30)
	m.Run = NewRunView("x", "v0.1.1", []string{"linux/amd64"}, []string{"path /p/x"})
	m.Run.Apply("[1/7] preflight ok (12ms)")
	m.Run.Apply("built x for linux/amd64")
	m.Run.Notes = []string{"## What changed", "- feat: notes"}
	out := plain(m.View())
	lower := strings.ToLower(out)
	for _, want := range []string{"projects", "steps", "preflight", "12ms", "build targets", "linux/amd64", "100%", "release notes", "feat: notes", "live step logs", "context info", "path /p/x"} {
		if !strings.Contains(lower, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestRichDashboardWideProgress(t *testing.T) {
	m := sized(withProjects("tquery"), 160, 32)
	m.Version = "v0.8.4"
	m.Job = &Job{Kind: "release", Project: "tquery", Running: true, Step: "[3/7] build"}
	m.Run = NewRunView("tquery", "v1.3.0", []string{"linux/amd64", "linux/arm64", "darwin/arm64", "windows/amd64"}, []string{"path /p/tquery"})
	m.Run.PrevTag = "v1.2.3"
	m.Run.Bump = "minor"
	m.Run.Apply("[1/7] preflight ok (200ms)")
	m.Run.Apply("[2/7] bump ok (100ms)")
	m.Run.Apply("[3/7] build")
	m.Run.Apply("built tquery for linux/amd64")
	m.Run.TickProgress(m.Run.Targets[1].Started.Add(1))
	out := plain(m.View())
	lines := checkLines(t, out, 160, 32)
	for _, l := range lines {
		if got := len([]rune(l)); got != 160 {
			t.Fatalf("line width %d != 160: %q", got, l)
		}
	}
	for _, want := range []string{"PROJECTS", "PIPELINE STEPS [2/7]", "BUILD TARGETS MATRIX", "CLIENT CONTRACT & ARTIFACTS", "[OK]", "[BUILD]", "[QUEUED]", "checksums.txt", "checksums.txt.minisig", "v1.2.3 -> v1.3.0"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestProjectSwitcherModal(t *testing.T) {
	m := sized(withProjects("alpha", "beta"), 80, 24)
	m, _ = m.Update(key('p'))
	if !m.ShowProjects {
		t.Fatal("expected ShowProjects true")
	}
	out := plain(m.View())
	if !strings.Contains(out, "PROJECTS") {
		t.Fatalf("missing PROJECTS modal:\n%s", out)
	}
	m, _ = m.Update(KeyMsg{Type: KeyEsc})
	if m.ShowProjects {
		t.Fatal("expected ShowProjects false after esc")
	}
}

func TestSettingsTwoPaneLayout(t *testing.T) {
	m := sized(withProjects("ship"), 120, 32)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), &config.Project{Name: "ship"}, "/p/ship")
	out := plain(m.View())
	lines := checkLines(t, out, 120, 32)
	for _, l := range lines[1 : len(lines)-1] {
		if got := len([]rune(l)); got != 120 {
			t.Fatalf("settings body line width %d != 120: %q", got, l)
		}
	}
	for _, want := range []string{"PREFERENCES", "General", "Update", "Signing", "Project", "Packaging", "Projects", "Release", "Doctor", "Shortcuts", "Default Build Targets", "Build Concurrency"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestPackageFormatsValidation(t *testing.T) {
	p := &config.Project{Name: "ship"}
	s := NewSettings(config.DefaultGlobal(), p, "/p/ship")
	if err := s.Apply(Field{Key: "package.formats", Value: "tar.gz, deb, rpm, xbps"}); err != nil {
		t.Fatalf("valid formats rejected: %v", err)
	}
	if len(p.Package.Formats) != 4 || p.Package.Formats[1] != "deb" {
		t.Fatalf("formats = %+v", p.Package.Formats)
	}
	if err := s.Apply(Field{Key: "package.formats", Value: "tar.gz, bogus"}); err == nil {
		t.Fatal("expected error for unknown format")
	}
}

func TestFormatsDropdownAndLicensePicker(t *testing.T) {
	m := sized(withProjects("ship"), 120, 36)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), &config.Project{Name: "ship"}, "/p/ship")
	m.Settings.DetectedLicense = "MIT"
	m.Settings.Category = 4 // Packaging
	m.Settings.FocusRight = true
	m.Settings.Selected = 0 // Package Formats
	m.Settings.rebuild()

	// Open multi-select formats dropdown
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Settings.Picker == nil || !m.Settings.Picker.Multi {
		t.Fatal("expected multi-select formats picker")
	}
	// tar.gz is locked and cannot be unchecked
	m, _ = m.Update(key(' '))
	if !m.Settings.Picker.Options[0].Selected {
		t.Fatal("tar.gz must stay locked/selected")
	}
	// Move to deb and toggle on, apply
	m, _ = m.Update(key('j'))
	m, _ = m.Update(key(' '))
	out := plain(m.View())
	if !strings.Contains(out, "SELECT PACKAGE FORMATS") || !strings.Contains(out, "[x] deb") {
		t.Fatalf("picker missing expected rows:\n%s", out)
	}
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if len(m.Settings.Project.Package.Formats) != 2 || m.Settings.Project.Package.Formats[0] != "tar.gz" || m.Settings.Project.Package.Formats[1] != "deb" {
		t.Fatalf("formats = %+v", m.Settings.Project.Package.Formats)
	}
	// Apply directly without tar.gz also prepends it
	if err := m.Settings.Apply(Field{Key: "package.formats", Value: "deb"}); err != nil {
		t.Fatalf("apply deb: %v", err)
	}
	if len(m.Settings.Project.Package.Formats) != 2 || m.Settings.Project.Package.Formats[0] != "tar.gz" {
		t.Fatalf("expected tar.gz prepended, got %+v", m.Settings.Project.Package.Formats)
	}

	// Open license dropdown and confirm repo-detected MIT is pre-selected
	m.Settings.Selected = 3 // License
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Settings.Picker == nil || m.Settings.Picker.Multi {
		t.Fatal("expected single-select license picker")
	}
	if got := m.Settings.Picker.Options[m.Settings.Picker.Cursor].Value; got != "MIT" {
		t.Fatalf("expected detected MIT selected, got %q", got)
	}
}

func TestAttachPackagesForm(t *testing.T) {
	m := withProjects("ship")
	m.Projects[0].Latest = "v0.1.2"
	m.Projects[0].Formats = []string{"tar.gz", "deb", "xbps"}
	m, _ = m.Update(key('a'))
	if m.Form == nil || m.Form.Action != "attach" {
		t.Fatalf("expected attach form, got %+v", m.Form)
	}
	if out := plain(m.View()); !strings.Contains(out, "Notes file (optional)") {
		t.Fatalf("attach form missing notes field:\n%s", out)
	}
	m.Form.Fields[fieldIndex(t, m.Form, "notes")].Value = "/tmp/release-notes.md"
	m, effects := m.Update(key('R'))
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	spec := effects[0].(StartJob).Spec
	if spec.Kind != "attach" || spec.Tag != "v0.1.2" || spec.Formats != "tar.gz,deb,xbps" || spec.NotesFile != "/tmp/release-notes.md" {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestMultilineErrorDoesNotBreakLayout(t *testing.T) {
	m := sized(withProjects("ship"), 140, 32)
	m.Job = &Job{Kind: "attach", Project: "ship", Running: true}
	m, _ = m.Update(JobEventMsg{Kind: "done", Err: errString("rpm: rpmbuild failed\nerror: line 2\nerror: line 3")})
	if strings.Contains(m.Status, "\n") {
		t.Fatalf("Status must be single-line, got %q", m.Status)
	}
	if len(m.Log) != 3 {
		t.Fatalf("expected all 3 error lines in Log, got %+v", m.Log)
	}
	lines := checkLines(t, m.View(), 140, 32)
	if len(lines) != 32 {
		t.Fatalf("got %d lines, want 32", len(lines))
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestReleaseFormModal(t *testing.T) {
	m := sized(withProjects("x"), 80, 24)
	m.Form = newReleaseForm(m.Projects[0])
	out := plain(m.View())
	for _, want := range []string{"RELEASE X", "Bump", "Draft", "Publish only", "[R] start", "(locked)", "[ browse... ]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestFileBrowserNavigation(t *testing.T) {
	dir := t.TempDir()
	fb := NewFileBrowser("notes", dir)
	if fb.Dir != dir {
		t.Fatalf("dir = %q, want %q", fb.Dir, dir)
	}
	if len(fb.Entries) == 0 || fb.Entries[0].Name != ".." {
		t.Fatalf("expected /.. first, got %+v", fb.Entries)
	}
}

func TestThemePickerLivePreview(t *testing.T) {
	m := sized(withProjects("ship"), 100, 26)
	if m.theme().ID != "default" {
		t.Fatalf("default theme = %q, want default", m.theme().ID)
	}
	m, _ = m.Update(key('t'))
	if !m.ShowThemes {
		t.Fatal("expected ShowThemes true")
	}
	out := plain(m.View())
	if !strings.Contains(out, "SELECT THEME") || !strings.Contains(out, "Catppuccin Mocha") || !strings.Contains(out, "Tokyo Night") {
		t.Fatalf("theme picker missing expected themes:\n%s", out)
	}
	// Move down to Catppuccin and cancel -> reverts to default
	m, _ = m.Update(key('j'))
	if m.theme().ID != "catppuccin" {
		t.Fatalf("preview theme = %q, want catppuccin", m.theme().ID)
	}
	m, _ = m.Update(KeyMsg{Type: KeyEsc})
	if m.ShowThemes || m.theme().ID != "default" {
		t.Fatalf("esc should revert to default, got ShowThemes=%v theme=%q", m.ShowThemes, m.theme().ID)
	}
}

func TestMatrixTracksAllPackageFormatsAndSkip(t *testing.T) {
	m := sized(withProjects("ship"), 150, 32)
	m.Run = NewRunView("ship", "v0.1.3", []string{"linux/amd64", "linux/arm64"}, nil)
	m.Run.Apply("built ship for linux/amd64")
	m.Run.Apply("packaged ship-0.1.3-1.x86_64.rpm")
	m.Run.Apply("skipped rpm for linux/arm64: rpm for aarch64 needs an aarch64 host")
	m.Run.Apply("packaged ship-0.1.3-1.x86_64.xbps")
	m.Run.Apply("signed checksums.txt")
	out := plain(m.View())
	for _, want := range []string{"amd64/rpm", "amd64/xbps", "arm64/rpm", "[SKIP]", "sign/minisig"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestHelpScreen(t *testing.T) {
	m := sized(New(), 80, 24)
	m.Screen = ScreenHelp
	out := plain(m.View())
	for _, want := range []string{"release", "filter", "quit"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestLogScreen(t *testing.T) {
	m := sized(New(), 80, 24)
	m.Screen = ScreenLog
	for i := 0; i < 100; i++ {
		m.Log = append(m.Log, "line "+string(rune('a'+i%26)))
	}
	m.LogScroll = 50
	out := plain(m.View())
	if !strings.Contains(out, "100 lines") {
		t.Fatalf("no position indicator:\n%s", out)
	}
	if !strings.Contains(out, "[esc] back") {
		t.Fatalf("no hint:\n%s", out)
	}
}

func TestFilterPrompt(t *testing.T) {
	m := sized(withProjects("tquery"), 80, 24)
	m.Filtering = true
	m.Filter = "tq"
	out := plain(m.View())
	if !strings.Contains(out, "filter: tq") || !strings.Contains(out, "[esc] cancel") {
		t.Fatalf("filter prompt missing:\n%s", out)
	}
}

func TestNarrowTerminalTruncates(t *testing.T) {
	m := sized(withProjects("a-very-long-project-name", "b"), 30, 10)
	m.Detail = []string{"a very long detail line that cannot possibly fit"}
	checkLines(t, m.View(), 30, 10)
}

func TestDirtyMarker(t *testing.T) {
	m := sized(New(), 80, 24)
	m.Projects = []ProjectRow{{Name: "dirtyone", Dirty: true}, {Name: "cleanone"}}
	if rows := m.FilteredProjects(); !rows[0].Dirty || rows[1].Dirty {
		t.Fatalf("rows = %+v", rows)
	}
	out := plain(m.View())
	if !strings.Contains(out, "1 dirty") {
		t.Fatalf("header missing dirty count:\n%s", out)
	}
}

func TestReleaseFormPrereleaseAndFlatAsset(t *testing.T) {
	row := ProjectRow{Name: "nexus", Path: "/p/nexus", Targets: []string{"linux/amd64"}, Formats: []string{"tar.gz"}, Asset: "flat", Prerelease: "beta"}
	m := sized(withProjects("nexus"), 120, 36)
	m.Projects[0] = row
	m, _ = m.Update(key('r'))
	if m.Form == nil {
		t.Fatal("release form not opened")
	}
	idx := map[string]int{}
	for i, fl := range m.Form.Fields {
		idx[fl.Key] = i
	}
	if m.Form.Fields[idx["pre"]].Value != "beta" {
		t.Fatalf("pre field = %q", m.Form.Fields[idx["pre"]].Value)
	}
	if m.Form.Fields[idx["asset"]].Value != "flat" {
		t.Fatalf("asset field = %q", m.Form.Fields[idx["asset"]].Value)
	}
	m.Form.Fields[idx["stable"]].Bool = true
	m.Form.Fields[idx["retag"]].Bool = true
	spec := m.Form.Spec()
	if spec.Pre != "beta" || !spec.Stable || !spec.Retag {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestRunViewFlatWorkspacePreview(t *testing.T) {
	r := NewRunViewWith("nexus", "v0.1.2-beta.1", []string{"linux/amd64"}, nil, "flat", []string{"nexus-cli", "nexus-node-agent"})
	if !r.Prerelease {
		t.Fatal("prerelease tag not detected")
	}
	for _, want := range []string{"nexus-cli-linux-amd64", "nexus-node-agent-linux-amd64"} {
		found := false
		for _, ar := range r.ArtifactRows {
			if ar.Name == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing flat artifact row %q in %+v", want, r.ArtifactRows)
		}
	}
	r.Apply("built nexus-cli for linux/amd64")
	r.Apply("built nexus-node-agent for linux/amd64")
	if got := r.Targets[0].Artifact; got != "nexus-cli,nexus-node-agent" {
		t.Fatalf("target artifact = %q", got)
	}
	r.Apply("packaged nexus-cli-linux-amd64")
	if r.Targets[0].Status != "ok" || r.Targets[0].Progress != 100 {
		t.Fatalf("target = %+v", r.Targets[0])
	}
}

func TestSettingsPrereleaseAndFlatAsset(t *testing.T) {
	p := &config.Project{Name: "nexus"}
	s := NewSettings(config.DefaultGlobal(), p, "/p/nexus")
	if err := s.Apply(Field{Key: "project.prerelease", Value: "beta"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(Field{Key: "project.asset", Value: "flat"}); err != nil {
		t.Fatal(err)
	}
	if p.Prerelease != "beta" || p.Build.Asset != "flat" {
		t.Fatalf("project = %+v", p)
	}
	s.rebuild()
	var asset, pre bool
	for _, f := range s.Fields {
		switch f.Key {
		case "project.asset":
			asset = strings.Contains(strings.Join(f.Options, ","), "flat")
		case "project.prerelease":
			pre = f.Value == "beta"
		}
	}
	if !asset || !pre {
		t.Fatalf("settings fields missing flat/prerelease: %+v", s.Fields)
	}
}

func TestSettingsUpdateCategory(t *testing.T) {
	m := sized(New(), 120, 36)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), nil, "")
	m.Settings.Category = 1 // Update
	m.Settings.UpdateInfo = upd.CheckResult{CheckedAt: "2026-12-21T12:00:00Z", Current: "0.1.3", Latest: "v0.1.4", Channel: "stable", Available: true}
	m.Settings.rebuild()
	out := plain(m.View())
	for _, want := range []string{"UPDATE", "Automatic Update Checks", "Check Interval", "Update Channel", "Check for Updates Now", "Install Available Update", "Rollback Last Update", "Update Status", "update available"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestReleaseFormShowsTargetPicker(t *testing.T) {
	m := sized(withProjects("rxlsx-viewer"), 100, 30)
	m, _ = m.Update(key('r'))
	idx := fieldIndex(t, m.Form, "targets")
	m.Form.Selected = idx
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	out := plain(m.View())
	for _, want := range []string{"SELECT BUILD TARGETS", "linux/amd64", "linux/arm64", "[x]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestOnboardingScreenLayout(t *testing.T) {
	m := sized(New(), 100, 26)
	m.Screen = ScreenOnboard
	m.Onboard = onboard.State{ConfigPath: "/home/u/.config/ship/config.toml", KeyPath: "/home/u/.config/ship/minisign.key", PublicKeyPath: "/home/u/.config/ship/minisign.pub", Detail: "no signing key configured"}
	out := plain(m.View())
	checkLines(t, out, 100, 26)
	for _, want := range []string{"FIRST-RUN ONBOARDING", "Welcome to ship", "/home/u/.config/ship/minisign.key", "Press Enter to create the key pair", "no-op in both the TUI and the CLI", "[enter] create signing key"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestTUIUsesEditReleaseInsteadOfAttachLabel(t *testing.T) {
	m := sized(withProjects("ship"), 140, 32)
	out := plain(m.View())
	if !strings.Contains(out, "[a] Edit Release") || strings.Contains(out, "[a] Attach") {
		t.Fatalf("dashboard footer should say Edit Release:\n%s", out)
	}
	m.Screen = ScreenHelp
	if help := plain(m.View()); !strings.Contains(help, "edit packages or notes on an existing release") {
		t.Fatalf("help should describe editing a release:\n%s", help)
	}
	s := NewSettings(config.DefaultGlobal(), nil, "")
	for _, f := range s.Fields {
		if f.Key == "op.attach" && f.Label != "Edit Release Packages / Notes" {
			t.Fatalf("settings label = %q", f.Label)
		}
	}
	row := withProjects("ship").Projects[0]
	form := newAttachForm(row, nil)
	if !strings.Contains(form.Title, "edit release:") {
		t.Fatalf("form title = %q", form.Title)
	}
}

func TestUpdateAvailableBannerIsProminentOnDashboardAndSettings(t *testing.T) {
	m := sized(withProjects("ship"), 140, 36)
	m.Version = "0.1.5"
	m.UpdateInfo = upd.CheckResult{
		CheckedAt: "2026-12-22T11:15:37Z", Current: "0.1.5", Latest: "v0.1.6", Channel: "stable", Available: true,
	}
	out := plain(m.View())
	checkLines(t, out, 140, 36)
	for _, want := range []string{"UPDATE AVAILABLE", "v0.1.6 is available", "running 0.1.5", "Install Available Update", "ship update"} {
		if !strings.Contains(out, want) {
			t.Fatalf("dashboard update banner missing %q:\n%s", want, out)
		}
	}
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), nil, "")
	m.Settings.Category = 1 // Update
	m.Settings.UpdateInfo = m.UpdateInfo
	m.Settings.rebuild()
	sout := plain(m.View())
	checkLines(t, sout, 140, 36)
	for _, want := range []string{"UPDATE AVAILABLE", "v0.1.6 is available", "running 0.1.5"} {
		if !strings.Contains(sout, want) {
			t.Fatalf("settings update banner missing %q:\n%s", want, sout)
		}
	}
}

func TestRichDashboardShowsShipLogo(t *testing.T) {
	m := sized(withProjects("ship"), 140, 36)
	m.Version = "0.1.5"
	out := plain(m.View())
	checkLines(t, out, 140, 36)
	for _, want := range []string{"PROJECTS", "▄█▀▀▀▀▀▀▀█▄", "▀█▄▄▄▄▄█▀", "j/k:move /:filter"} {
		if !strings.Contains(out, want) {
			t.Fatalf("rich dashboard missing %q:\n%s", want, out)
		}
	}
}
