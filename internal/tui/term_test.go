package tui

import "testing"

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
