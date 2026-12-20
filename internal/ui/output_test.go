package ui

import (
	"strings"
	"testing"
)

func TestTableAlignsColumns(t *testing.T) {
	var b strings.Builder
	Table(&b, []string{"NAME", "TAG"}, [][]string{{"tquery", "v0.1.3"}, {"x", "v1"}})
	want := "NAME    TAG\ntquery  v0.1.3\nx       v1\n"
	if b.String() != want {
		t.Fatalf("got %q", b.String())
	}
}

func TestJSONIsStable(t *testing.T) {
	var b strings.Builder
	JSON(&b, struct {
		A int `json:"a"`
	}{1})
	if b.String() != "{\"a\":1}\n" {
		t.Fatalf("got %q", b.String())
	}
}
