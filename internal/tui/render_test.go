package tui

import (
	"regexp"
	"strings"
	"testing"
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

func TestRunScreenShowsNotesAndTargets(t *testing.T) {
	m := sized(withProjects("x"), 100, 30)
	m.Screen = ScreenRun
	m.Run = NewRunView("x", "v0.1.1", []string{"linux/amd64"}, []string{"path /p/x"})
	m.Run.Apply("[1/7] preflight ok (12ms)")
	m.Run.Apply("built x for linux/amd64")
	m.Run.Notes = []string{"## What changed", "- feat: notes"}
	out := plain(m.View())
	for _, want := range []string{"pipeline steps", "preflight", "build targets", "linux/amd64", "release notes", "feat: notes", "live logs", "context", "path /p/x"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestReleaseFormModal(t *testing.T) {
	m := sized(withProjects("x"), 80, 24)
	m.Form = newReleaseForm(m.Projects[0])
	out := plain(m.View())
	for _, want := range []string{"release x", "Bump", "Draft", "Publish only", "R start"} {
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
	if !strings.Contains(out, "esc back") {
		t.Fatalf("no hint:\n%s", out)
	}
}

func TestFilterPrompt(t *testing.T) {
	m := sized(withProjects("tquery"), 80, 24)
	m.Filtering = true
	m.Filter = "tq"
	out := plain(m.View())
	if !strings.Contains(out, "filter: tq") || !strings.Contains(out, "esc cancel") {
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
