package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/release"
)

// RunJob executes spec, streaming events to out and ending with a done event.
func RunJob(ctx context.Context, spec JobSpec, out chan<- Msg) {
	var err error
	w := &eventWriter{out: out}
	switch spec.Kind {
	case "release":
		_, err = release.Run(ctx, release.Options{Dir: spec.Path, Tag: spec.Tag, Log: w})
	case "verify":
		var summary string
		summary, err = release.Verify(ctx, release.VerifyOptions{Dir: spec.Path, Tag: spec.Tag, Log: w})
		if summary != "" {
			out <- JobEventMsg{Kind: "log", Line: summary}
		}
	default:
		err = fmt.Errorf("unknown job %q", spec.Kind)
	}
	out <- JobEventMsg{Kind: "done", Err: err}
}

// eventWriter turns pipeline output into log events, one per line.
type eventWriter struct {
	out chan<- Msg
}

func (w *eventWriter) Write(p []byte) (int, error) {
	for _, line := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		if line == "" {
			continue
		}
		kind := "log"
		if strings.HasPrefix(line, "[") && strings.Contains(line, "/") {
			kind = "step"
		}
		w.out <- JobEventMsg{Kind: kind, Line: line}
	}
	return len(p), nil
}
