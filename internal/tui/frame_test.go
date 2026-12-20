package tui

import (
	"strings"
	"testing"
)

func TestFramePaintsOwnBackground(t *testing.T) {
	m := sized(withProjects("x"), 40, 10)
	if !strings.Contains(frame(m), sgrBase) {
		t.Fatal("frame does not set the app background")
	}
	m.NoColor = true
	if strings.Contains(frame(m), sgrBase) {
		t.Fatal("background set with NoColor")
	}
}

func TestFrameUsesCRLF(t *testing.T) {
	m := sized(withProjects("x"), 40, 10)
	f := frame(m)
	if strings.Contains(strings.ReplaceAll(f, "\r\n", ""), "\n") {
		t.Fatal("bare LF in frame: raw mode needs CRLF or lines start at the wrong column")
	}
	if !strings.HasPrefix(f, homeCursor) || !strings.Contains(f, clearBelow) {
		t.Fatalf("frame = %q", f)
	}
}
