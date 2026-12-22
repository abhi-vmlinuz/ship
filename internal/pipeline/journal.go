package pipeline

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

const (
	StatusPending = "pending"
	StatusRunning = "running"
	StatusDone    = "done"
	StatusSkipped = "skipped"
	StatusFailed  = "failed"
)

type StepState struct {
	Status     string `json:"status"`
	Error      string `json:"error,omitempty"`
	Detail     string `json:"detail,omitempty"`
	StartedAt  string `json:"started_at,omitempty"`
	FinishedAt string `json:"finished_at,omitempty"`
}

type Journal struct {
	Tag    string               `json:"tag"`
	Steps  map[string]StepState `json:"steps"`
	Assets []string             `json:"assets,omitempty"`

	path string
}

func JournalPath(project, tag string) string {
	return filepath.Join(config.StateDir(), project, tag+".json")
}

// LatestJournal finds a project's most recent release journal.
func LatestJournal(project string) (tag, path string) {
	matches, _ := filepath.Glob(filepath.Join(config.StateDir(), project, "v*.json"))
	if len(matches) == 0 {
		return "", ""
	}
	sort.Slice(matches, func(i, j int) bool {
		fi, _ := os.Stat(matches[i])
		fj, _ := os.Stat(matches[j])
		return fi.ModTime().After(fj.ModTime())
	})
	return strings.TrimSuffix(filepath.Base(matches[0]), ".json"), matches[0]
}

func LoadJournal(path string) (*Journal, error) {
	j := &Journal{Steps: map[string]StepState{}, path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return j, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, j); err != nil {
		return nil, err
	}
	if j.Steps == nil {
		j.Steps = map[string]StepState{}
	}
	return j, nil
}

func (j *Journal) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
