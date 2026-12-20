package pipeline

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestRunnerRecordsSteps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.json")
	j, _ := LoadJournal(path)
	var ran []string
	steps := []Step{
		{Name: "a", Run: func(context.Context, *Context) error { ran = append(ran, "a"); return nil }},
		{Name: "b", Run: func(context.Context, *Context) error { ran = append(ran, "b"); return nil }},
	}
	if err := (&Runner{Steps: steps, Journal: j}).Run(context.Background(), &Context{Tag: "v1", Journal: j}); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 2 {
		t.Fatalf("ran = %v", ran)
	}
	saved, _ := LoadJournal(path)
	if saved.Steps["a"].Status != "done" || saved.Steps["b"].Status != "done" {
		t.Fatalf("journal = %+v", saved.Steps)
	}
}

func TestRunnerStopsOnFailureAndResumes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.json")
	j, _ := LoadJournal(path)
	calls := 0
	fail := true
	steps := []Step{{Name: "build", Run: func(context.Context, *Context) error {
		calls++
		if fail {
			return errors.New("boom")
		}
		return nil
	}}}
	if err := (&Runner{Steps: steps, Journal: j}).Run(context.Background(), &Context{Tag: "v1", Journal: j}); err == nil {
		t.Fatal("want error")
	}
	fail = false
	j2, _ := LoadJournal(path)
	if err := (&Runner{Steps: steps, Journal: j2, Resume: true}).Run(context.Background(), &Context{Tag: "v1", Journal: j2}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d", calls)
	}
}
