package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func drain(t *testing.T, ch chan Msg) []JobEventMsg {
	t.Helper()
	var out []JobEventMsg
	for {
		select {
		case msg := <-ch:
			ev, ok := msg.(JobEventMsg)
			if !ok {
				t.Fatalf("unexpected msg %T", msg)
			}
			out = append(out, ev)
			if ev.Kind == "done" {
				return out
			}
		default:
			t.Fatalf("channel blocked; got %+v so far", out)
		}
	}
}

func TestEventWriterSplitsLines(t *testing.T) {
	ch := make(chan Msg, 10)
	w := &eventWriter{out: ch}
	if _, err := w.Write([]byte("built tq for linux/amd64\n[3/7] build ok (1.2s)\n")); err != nil {
		t.Fatal(err)
	}
	close(ch)
	var lines []string
	var kinds []string
	for msg := range ch {
		ev := msg.(JobEventMsg)
		lines = append(lines, ev.Line)
		kinds = append(kinds, ev.Kind)
	}
	if len(lines) != 2 || lines[0] != "built tq for linux/amd64" {
		t.Fatalf("lines = %v", lines)
	}
	if kinds[1] != "step" {
		t.Fatalf("kinds = %v", kinds)
	}
}

func TestRunJobUnknownKind(t *testing.T) {
	ch := make(chan Msg, 10)
	RunJob(context.Background(), JobSpec{Kind: "nope"}, ch)
	events := drain(t, ch)
	last := events[len(events)-1]
	if last.Kind != "done" || last.Err == nil || !strings.Contains(last.Err.Error(), "nope") {
		t.Fatalf("events = %+v", events)
	}
}

func TestRunJobVersion(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "v.go"), []byte("const Version = \"0.1.0\"\n"), 0o644)
	if err := config.SaveProject(repo, config.Project{
		Name:    "x",
		Version: config.ProjectVersion{Files: []config.VersionFile{{Path: "v.go", Pattern: `const Version = "{{version}}"`}}},
	}); err != nil {
		t.Fatal(err)
	}
	ch := make(chan Msg, 10)
	RunJob(context.Background(), JobSpec{Kind: "version", Project: "x", Path: repo, Tag: "0.2.0"}, ch)
	events := drain(t, ch)
	if events[len(events)-1].Err != nil {
		t.Fatal(events[len(events)-1].Err)
	}
	b, _ := os.ReadFile(filepath.Join(repo, "v.go"))
	if !strings.Contains(string(b), "0.2.0") {
		t.Fatalf("v.go = %q", b)
	}
}

func TestRunJobVersionWithoutSources(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	config.SaveProject(repo, config.Project{Name: "x"})
	ch := make(chan Msg, 10)
	RunJob(context.Background(), JobSpec{Kind: "version", Path: repo, Tag: "1.0.0"}, ch)
	events := drain(t, ch)
	if events[len(events)-1].Err == nil {
		t.Fatal("want an error when there are no version files")
	}
}
