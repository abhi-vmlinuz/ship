package tui

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/release"
	"github.com/abhi-vmlinuz/ship/internal/version"
)

// RunJob executes spec, streaming events to out and ending with a done event.
func RunJob(ctx context.Context, spec JobSpec, out chan<- Msg) {
	var err error
	w := &eventWriter{out: out}
	switch spec.Kind {
	case "release":
		_, err = release.Run(ctx, release.Options{
			Dir: spec.Path, Tag: spec.Tag, Bump: spec.Bump, Targets: spec.Targets,
			Formats: splitList(spec.Formats), Pre: spec.Pre, Stable: spec.Stable,
			Draft: spec.Draft, Retag: spec.Retag, DryRun: spec.DryRun, NotesFile: spec.NotesFile,
			Resume: spec.Resume, PublishOnly: spec.PublishOnly, NoCommit: spec.NoCommit,
			Log: w,
		})
	case "verify":
		var summary string
		summary, err = release.Verify(ctx, release.VerifyOptions{Dir: spec.Path, Tag: spec.Tag, Log: w})
		if summary != "" {
			out <- JobEventMsg{Kind: "log", Line: summary}
		}
	case "attach":
		var tag string
		tag, err = release.Attach(ctx, release.AttachOptions{
			Dir:       spec.Path,
			Tag:       spec.Tag,
			Formats:   splitList(spec.Formats),
			NotesFile: spec.NotesFile,
			DryRun:    spec.DryRun,
			Log:       w,
		})
		if err == nil && tag != "" {
			if spec.DryRun {
				out <- JobEventMsg{Kind: "log", Line: "dry run: edit release " + tag + " (nothing changed)"}
			} else {
				out <- JobEventMsg{Kind: "log", Line: "edited release " + tag}
			}
		}
	case "version":
		err = runVersionJob(spec, w)
	default:
		err = fmt.Errorf("unknown job %q", spec.Kind)
	}
	out <- JobEventMsg{Kind: "done", Err: err}
}

// runVersionJob rewrites every version source of a project.
func runVersionJob(spec JobSpec, w io.Writer) error {
	p, err := config.LoadProject(spec.Path)
	if err != nil {
		return err
	}
	if len(p.Version.Files) == 0 {
		return fmt.Errorf("no version files configured for %s", p.Name)
	}
	for _, vf := range p.Version.Files {
		if err := version.BumpIn(filepath.Join(spec.Path, vf.Path), vf.Section, vf.Pattern, spec.Tag); err != nil {
			return err
		}
		fmt.Fprintf(w, "bumped %s to %s\n", vf.Path, spec.Tag)
	}
	return nil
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
