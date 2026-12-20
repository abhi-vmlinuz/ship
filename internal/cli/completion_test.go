package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestCompletionPrintsScript(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"completion", "bash"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out.String(), "add") {
		t.Fatalf("out = %q", out.String())
	}
}

func TestCompletionRejectsUnknownShell(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"completion", "nope"}, &out, &errb); code != 2 {
		t.Fatalf("exit = %d", code)
	}
}
