package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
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

// journalSummary describes the newest release journal for a project.
func journalSummary(project string) string {
	matches, _ := filepath.Glob(filepath.Join(config.StateDir(), project, "v*.json"))
	if len(matches) == 0 {
		return ""
	}
	sort.Slice(matches, func(i, j int) bool {
		fi, _ := os.Stat(matches[i])
		fj, _ := os.Stat(matches[j])
		return fi.ModTime().After(fj.ModTime())
	})
	j, err := pipeline.LoadJournal(matches[0])
	if err != nil {
		return ""
	}
	tag := strings.TrimSuffix(filepath.Base(matches[0]), ".json")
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
