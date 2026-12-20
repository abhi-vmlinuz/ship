package tui

import (
	"strings"
	"testing"
)

func key(r rune) KeyMsg { return KeyMsg{Type: KeyRune, Rune: r} }

func withProjects(names ...string) Model {
	m := New()
	for _, n := range names {
		m.Projects = append(m.Projects, ProjectRow{Name: n, Path: "/p/" + n, Latest: "v0.1.0", NextTag: "v0.1.1"})
	}
	return m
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

func TestConfirmReleaseStartsJob(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	if m.Confirm == nil || !strings.Contains(m.Confirm.Title, "x") {
		t.Fatalf("confirm = %+v", m.Confirm)
	}
	m, effects := m.Update(key('y'))
	if m.Confirm != nil {
		t.Fatal("confirm should close")
	}
	if m.Job == nil || !m.Job.Running {
		t.Fatalf("job = %+v", m.Job)
	}
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	sj, ok := effects[0].(StartJob)
	if !ok || sj.Spec.Kind != "release" || sj.Spec.Tag != "v0.1.1" {
		t.Fatalf("effect = %+v", effects[0])
	}
}

func TestConfirmCancel(t *testing.T) {
	m := withProjects("x")
	m, _ = m.Update(key('r'))
	m, effects := m.Update(key('n'))
	if m.Confirm != nil || len(effects) != 0 || m.Job != nil {
		t.Fatalf("confirm=%+v effects=%+v job=%+v", m.Confirm, effects, m.Job)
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
	if len(m.Log) != 1 || m.Log[0] != "built tq for linux/amd64" {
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
