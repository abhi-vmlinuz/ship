package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
	"github.com/abhi-vmlinuz/ship/internal/notes"
	"github.com/abhi-vmlinuz/ship/internal/pipeline"
	"github.com/abhi-vmlinuz/ship/internal/release"
	"github.com/abhi-vmlinuz/ship/internal/version"
)

// CollectProjects gathers one row per registered project.
func CollectProjects() []ProjectRow {
	paths, err := config.LoadRegistry()
	if err != nil {
		return nil
	}
	rows := make([]ProjectRow, 0, len(paths))
	for _, path := range paths {
		row := ProjectRow{Path: path, Latest: "-", NextTag: "?", Forge: "?"}
		if p, err := config.LoadProject(path); err == nil {
			row.Name, row.Forge, row.Targets = p.Name, p.Forge, p.Build.Targets
		}
		if st, err := detect.Repo(path); err == nil {
			row.Latest = release.LatestTag(st.Tags)
			row.Dirty = st.Dirty
			row.Forge = st.Forge
			if row.Name == "" {
				row.Name = st.Name
			}
		} else {
			row.Err = err.Error()
		}
		if row.Name == "" {
			row.Name = filepath.Base(path)
		}
		if next, err := release.NextTag(row.Latest, "patch"); err == nil {
			row.NextTag = next
		}
		row.Journal = journalSummary(row.Name)
		rows = append(rows, row)
	}
	return rows
}

// newestJournal finds a project's most recent release journal.
func newestJournal(project string) (tag, path string) {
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

// CollectRelease seeds the release panes from the newest journal and the
// notes the next release would publish.
func CollectRelease(row ProjectRow) *RunView {
	r := NewRunView(row.Name, "", row.Targets, nil)
	tag, path := newestJournal(row.Name)
	if path != "" {
		if j, err := pipeline.LoadJournal(path); err == nil {
			r.Tag = tag
			r.Done = true
			for name, st := range j.Steps {
				for i := range r.Steps {
					if r.Steps[i].Name != name {
						continue
					}
					switch st.Status {
					case pipeline.StatusDone:
						r.Steps[i].Status = "ok"
					case pipeline.StatusFailed:
						r.Steps[i].Status = "failed"
						r.Steps[i].Detail = st.Error
					case pipeline.StatusRunning:
						r.Steps[i].Status = "running"
					}
				}
			}
			for _, a := range j.Assets {
				r.Artifacts = append(r.Artifacts, filepath.Base(a))
			}
		}
	}
	for i := range r.Targets {
		osArch := strings.ReplaceAll(r.Targets[i].Name, "/", "_")
		for _, a := range r.Artifacts {
			if strings.Contains(a, "_"+osArch+".tar.gz") {
				r.Targets[i].Status = "ok"
			}
		}
	}
	if lines, err := previewNotes(row.Path); err == nil {
		r.Notes = lines
	}
	return r
}

// journalSummary describes the newest release journal for a project.
func journalSummary(project string) string {
	tag, path := newestJournal(project)
	if path == "" {
		return ""
	}
	j, err := pipeline.LoadJournal(path)
	if err != nil {
		return ""
	}
	done, failed := 0, ""
	for name, st := range j.Steps {
		switch st.Status {
		case pipeline.StatusDone:
			done++
		case pipeline.StatusFailed:
			failed = name
		}
	}
	if failed != "" {
		return fmt.Sprintf("%s failed at %s", tag, failed)
	}
	return fmt.Sprintf("%s %d/%d steps", tag, done, len(j.Steps))
}

// CollectDetail renders the detail pane for one project.
func CollectDetail(row ProjectRow) []string {
	lines := []string{"path     " + row.Path}
	if st, err := detect.Repo(row.Path); err == nil {
		line := "branch   " + st.Branch + " @ " + st.Head
		if st.Dirty {
			line += "  dirty"
		}
		lines = append(lines, line)
	}
	if row.Journal != "" {
		lines = append(lines, "journal  "+row.Journal)
	}
	p, err := config.LoadProject(row.Path)
	if err != nil {
		return lines
	}
	targets := row.Targets
	if len(targets) == 0 {
		targets = p.Build.Targets
	}
	lines = append(lines, fmt.Sprintf("adapter  %s  targets %s", p.Build.Adapter, strings.Join(targets, ",")))
	lines = append(lines, fmt.Sprintf("latest   %s  next %s", row.Latest, row.NextTag))
	for _, vf := range p.Version.Files {
		v := "?"
		if got, err := version.ReadIn(filepath.Join(row.Path, vf.Path), vf.Section, vf.Pattern); err == nil {
			v = got
		}
		lines = append(lines, fmt.Sprintf("version  %s = %s", vf.Path, v))
	}
	return lines
}

// previewNotes renders the notes a release would publish.
func previewNotes(dir string) ([]string, error) {
	latest := ""
	if repo, err := detect.Repo(dir); err == nil {
		latest = release.LatestTag(repo.Tags)
	}
	n, err := notes.Generate(dir, latest, "HEAD")
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimRight(n, "\n"), "\n"), nil
}
