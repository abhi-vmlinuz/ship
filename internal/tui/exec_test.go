package tui

import (
	"context"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestExecEffectsRefreshIncludesDetail(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	repo := initRepo(t)
	if err := config.SaveProject(repo, config.Project{Name: "demo"}); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveRegistry([]string{repo}); err != nil {
		t.Fatal(err)
	}

	ch := make(chan Msg, 10)
	// The model has no projects yet; the refresh must still fill the detail
	// for the project it just discovered.
	var cancel context.CancelFunc
	execEffects(New(), []Effect{Refresh{}}, ch, &cancel)
	msg, ok := (<-ch).(RefreshMsg)
	if !ok {
		t.Fatalf("got %T", msg)
	}
	if len(msg.Projects) != 1 {
		t.Fatalf("projects = %+v", msg.Projects)
	}
	if len(msg.Detail) == 0 {
		t.Fatal("detail not collected for the discovered project")
	}
}
