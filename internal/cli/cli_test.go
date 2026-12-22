package cli

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"--version"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got, want := out.String(), fmt.Sprintf("ship %s\n", Version); got != want {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunUnknownCommand(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"nope"}, &out, &errb); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errb.String(), "usage:") {
		t.Fatalf("stderr = %q", errb.String())
	}
}

func TestUpdateUsage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := Run([]string{"update", "extra"}, &out, &errb); code != 2 {
		t.Fatalf("project arg exit = %d", code)
	}
	errb.Reset()
	if code := Run([]string{"update", "--channel", "nope"}, &out, &errb); code != 2 {
		t.Fatalf("bad channel exit = %d", code)
	}
	errb.Reset()
	if code := Run([]string{"update"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "--yes") {
		t.Fatalf("unattended update exit = %d stderr = %q", code, errb.String())
	}
}

func TestBareShipOpensTUI(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run(nil, &out, &errb); code != 1 {
		t.Fatalf("bare ship in non-terminal should exit 1, got %d", code)
	}
	if !strings.Contains(out.String(), "TUI needs a terminal") {
		t.Fatalf("bare ship did not try to open TUI: stdout=%q stderr=%q", out.String(), errb.String())
	}
}
