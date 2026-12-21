package tui

import (
	"strings"
	"testing"
)

func TestFramePaintsOwnBackground(t *testing.T) {
	m := sized(withProjects("x"), 40, 10)
	// Default (Terminal) theme leaves the terminal background transparent.
	if strings.Contains(frame(m), "\x1b[48;2;") {
		t.Fatal("default terminal theme should not force a solid RGB background")
	}
	// A solid theme (e.g. catppuccin) paints its own RGB background.
	m.ThemeIdx = themeIndex("catppuccin")
	if !strings.Contains(frame(m), "\x1b[48;2;30;30;46m") {
		t.Fatal("solid theme frame does not set its RGB background")
	}
	m.NoColor = true
	if strings.Contains(frame(m), "\x1b[48;2;") {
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
