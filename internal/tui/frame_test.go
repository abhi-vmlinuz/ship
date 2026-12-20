package tui

import (
	"strings"
	"testing"
)

func TestFrameUsesCRLF(t *testing.T) {
	m := sized(withProjects("x"), 40, 10)
	f := frame(m)
	if strings.Contains(strings.ReplaceAll(f, "\r\n", ""), "\n") {
		t.Fatal("bare LF in frame: raw mode needs CRLF or lines start at the wrong column")
	}
	if !strings.HasPrefix(f, homeCursor) || !strings.HasSuffix(f, clearBelow) {
		t.Fatalf("frame = %q", f)
	}
}
