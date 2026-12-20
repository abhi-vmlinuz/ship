package history

import (
	"path/filepath"
	"testing"
)

func TestAppendAndRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	if err := Append(path, Entry{Project: "tquery", Tag: "v0.1.4"}); err != nil {
		t.Fatal(err)
	}
	if err := Append(path, Entry{Project: "ports", Tag: "v0.1.3"}); err != nil {
		t.Fatal(err)
	}
	entries, err := Read(path, 1)
	if err != nil || len(entries) != 1 || entries[0].Tag != "v0.1.3" {
		t.Fatalf("%v %v", entries, err)
	}
	all, _ := Read(path, 10)
	if len(all) != 2 || all[0].Project != "tquery" {
		t.Fatalf("%v", all)
	}
}
