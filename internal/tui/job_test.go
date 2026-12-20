package tui

import (
	"context"
	"strings"
	"testing"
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
