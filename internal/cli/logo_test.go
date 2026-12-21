package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestLogoPrintsArt(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	var out, errb bytes.Buffer
	if code := Run([]string{"logo"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out.String(), "▀") {
		t.Fatalf("no half-block art: %q", out.String()[:50])
	}
}

func TestLogoRespectsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var out, errb bytes.Buffer
	if code := Run([]string{"logo"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if strings.Contains(out.String(), "[") {
		t.Fatal("ANSI escapes printed with NO_COLOR")
	}
	if !strings.Contains(out.String(), "#") {
		t.Fatalf("no shade preview: %q", out.String()[:50])
	}
}
