package tui

import (
	"testing"

	upd "github.com/abhi-vmlinuz/ship/internal/update"
)

func TestDecodeKeys(t *testing.T) {
	got := decodeKeys([]byte{'j', 0x1b, '[', 'B', 0x1b, '[', 'A', 3, 13, 127})
	want := []KeyMsg{
		{Type: KeyRune, Rune: 'j'},
		{Type: KeyDown},
		{Type: KeyUp},
		{Type: KeyCtrlC},
		{Type: KeyEnter},
		{Type: KeyBackspace},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("key %d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestDecodeLoneEsc(t *testing.T) {
	got := decodeKeys([]byte{0x1b})
	if len(got) != 1 || got[0].Type != KeyEsc {
		t.Fatalf("got %+v", got)
	}
}

func TestCachedUpdateForMatchesCurrentVersion(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := upd.SaveResult(upd.CheckResult{
		CheckedAt: "2026-12-22T11:15:37Z", Current: "0.1.5", Latest: "v0.1.6", Channel: "stable", Available: true,
	}); err != nil {
		t.Fatal(err)
	}
	got := cachedUpdateFor("0.1.5")
	if !got.Available || got.Latest != "v0.1.6" {
		t.Fatalf("cached update for 0.1.5 = %+v", got)
	}
	if got := cachedUpdateFor("0.1.6"); got.Available {
		t.Fatalf("cache from old version leaked into 0.1.6: %+v", got)
	}
	if err := upd.SaveResult(upd.CheckResult{CheckedAt: "2026-12-22T11:15:37Z", Current: "0.1.5", Latest: "v0.1.5", Available: false}); err != nil {
		t.Fatal(err)
	}
	if got := cachedUpdateFor("0.1.5"); got.Available {
		t.Fatalf("non-available cache showed as available: %+v", got)
	}
}
