package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/provider"
)

// Context carries everything a release step needs.
type Context struct {
	Project     config.Project
	Global      config.Global
	Tag         string
	Version     string
	Targets     []adapter.Target
	Formats     []string // package formats; empty uses the project's
	Artifacts   map[string][]adapter.Artifact
	Assets      []string
	Notes       string
	Provider    provider.Provider
	DryRun      bool
	Draft       bool
	Prerelease  bool
	NoCommit    bool
	Retag       bool
	UpdateNotes bool
	PublishOnly bool
	WorkDir     string
	Journal     *Journal
	Log         io.Writer
}

type Step struct {
	Name string
	Run  func(context.Context, *Context) error
}

// SkipError marks a step as intentionally skipped rather than failed.
type SkipError struct{ Reason string }

func (e *SkipError) Error() string { return e.Reason }

// Skip returns a SkipError with a human-readable reason.
func Skip(reason string) error { return &SkipError{Reason: reason} }

// SelectSteps keeps only the named steps, preserving order.
func SelectSteps(steps []Step, names []string) []Step {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var out []Step
	for _, s := range steps {
		if want[s.Name] {
			out = append(out, s)
		}
	}
	return out
}

type Runner struct {
	Steps   []Step
	Journal *Journal
	Resume  bool
}

func (r *Runner) Run(ctx context.Context, rc *Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	j := r.Journal
	if j == nil {
		j = rc.Journal
	}
	if j == nil {
		return fmt.Errorf("pipeline: no journal")
	}
	rc.Journal = j
	total := len(r.Steps)
	for i, s := range r.Steps {
		label := fmt.Sprintf("[%d/%d] %s", i+1, total, s.Name)
		if r.Resume && (j.Steps[s.Name].Status == StatusDone || j.Steps[s.Name].Status == StatusSkipped) {
			logf(rc, "%s skipped (done)\n", label)
			continue
		}
		start := time.Now()
		save := func() error {
			if rc.DryRun {
				return nil
			}
			return j.Save(j.path)
		}
		logf(rc, "%s\n", label)
		st := StepState{Status: StatusRunning, StartedAt: time.Now().Format(time.RFC3339)}
		j.Steps[s.Name] = st
		if err := save(); err != nil {
			return err
		}
		err := s.Run(ctx, rc)
		st.FinishedAt = time.Now().Format(time.RFC3339)
		if err != nil {
			var skip *SkipError
			if errors.As(err, &skip) {
				st.Status = StatusSkipped
				st.Detail = skip.Reason
				j.Steps[s.Name] = st
				if err := save(); err != nil {
					return err
				}
				if skip.Reason != "" {
					logf(rc, "%s skipped (%s)\n", label, skip.Reason)
				} else {
					logf(rc, "%s skipped\n", label)
				}
				continue
			}
			st.Status = StatusFailed
			st.Error = err.Error()
			j.Steps[s.Name] = st
			_ = save()
			logf(rc, "%s failed: %v\n", label, err)
			return fmt.Errorf("%s: %w", s.Name, err)
		}
		logf(rc, "%s ok (%s)\n", label, time.Since(start).Round(time.Millisecond))
		st.Status = StatusDone
		j.Steps[s.Name] = st
		if err := save(); err != nil {
			return err
		}
	}
	return nil
}
