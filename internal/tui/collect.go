package tui

import (
	"fmt"
	"os"
	"path/filepath"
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
			row.Formats = p.Package.EffectiveFormats()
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

// CollectRelease seeds the release panes from the newest journal and the
// notes the next release would publish.
func CollectRelease(row ProjectRow) *RunView {
	r := NewRunView(row.Name, row.NextTag, row.Targets, nil)
	r.PrevTag = row.Latest
	r.Forge = row.Forge
	if st, err := detect.Repo(row.Path); err == nil {
		r.Branch = st.Branch
		if st.Dirty {
			r.Branch += " (dirty)"
		} else {
			r.Branch += " (clean)"
		}
	}
	if p, err := config.LoadProject(row.Path); err == nil {
		r.Adapter = p.Build.Adapter
		if p.Sign.Key != "" {
			r.SignKey = p.Sign.Key
		}
	}
	if r.SignKey == "" {
		if g, err := config.LoadGlobal(); err == nil && g.Sign.Key != "" {
			r.SignKey = g.Sign.Key
		}
	}
	tag, path := pipeline.LatestJournal(row.Name)
	if path != "" {
		r.JournalPath = path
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
			// Reset artifact rows to reflect actual journal assets + checksums
			r.ArtifactRows = []ArtifactRow{
				{Name: "checksums.txt", Status: "pending", Note: "pending package step"},
				{Name: "checksums.txt.minisig", Status: "pending", Note: "pending sign step"},
			}
			for _, a := range j.Assets {
				base := filepath.Base(a)
				r.Artifacts = append(r.Artifacts, base)
				size := formatFileSize(a)
				note := "ready"
				if strings.HasSuffix(base, ".minisig") {
					note = "signed"
				}
				ar := r.ensureArtifactRow(base)
				ar.Status = "ok"
				ar.Size = size
				ar.Note = note
			}
		}
	}
	for i := range r.Targets {
		osArch := strings.ReplaceAll(r.Targets[i].Name, "/", "_")
		found := false
		for _, a := range r.Artifacts {
			if strings.Contains(a, "_"+osArch+".tar.gz") {
				r.Targets[i].Status = "ok"
				r.Targets[i].Progress = 100
				r.Targets[i].Artifact = a
				found = true
			}
		}
		if !found && r.Tag != "" {
			arch := expectedArchiveName(row.Name, r.Tag, r.Targets[i].Name)
			r.Targets[i].Artifact = arch
			ar := r.ensureArtifactRow(arch)
			if ar.Status == "" {
				ar.Status = "pending"
				ar.Note = "queued"
			}
		}
	}
	// Also show non-tar package assets (.deb, .rpm, .xbps) in the targets matrix.
	for _, a := range r.Artifacts {
		if strings.HasSuffix(a, ".deb") || strings.HasSuffix(a, ".rpm") || strings.HasSuffix(a, ".xbps") {
			r.Targets = append(r.Targets, TargetRow{
				Name:     formatLabelForArtifact(a),
				Status:   "ok",
				Progress: 100,
				Artifact: a,
			})
		}
	}
	if lines, err := previewNotes(row.Path); err == nil {
		r.Notes = lines
	}
	return r
}

func formatFileSize(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	b := float64(info.Size())
	switch {
	case b >= 1024*1024:
		return fmt.Sprintf("%.1f MB", b/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%.1f KB", b/1024)
	default:
		return fmt.Sprintf("%d B", info.Size())
	}
}

// journalSummary describes the newest release journal for a project.
func journalSummary(project string) string {
	tag, path := pipeline.LatestJournal(project)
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

// detectRepoLicense inspects LICENSE/COPYING files at the repo root and
// returns a best-effort SPDX identifier (or "" if none matches).
func detectRepoLicense(dir string) string {
	if dir == "" {
		return ""
	}
	for _, name := range []string{"LICENSE", "LICENSE.md", "LICENSE.txt", "COPYING", "COPYING.md"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		text := strings.ToLower(string(b))
		switch {
		case strings.Contains(text, "mit license") || strings.Contains(text, "permission is hereby granted, free of charge"):
			return "MIT"
		case strings.Contains(text, "apache license") && strings.Contains(text, "version 2.0"):
			return "Apache-2.0"
		case strings.Contains(text, "gnu general public license") && strings.Contains(text, "version 3"):
			return "GPL-3.0-only"
		case strings.Contains(text, "gnu general public license") && strings.Contains(text, "version 2"):
			return "GPL-2.0-only"
		case strings.Contains(text, "gnu lesser general public license") && strings.Contains(text, "version 3"):
			return "LGPL-3.0-only"
		case strings.Contains(text, "mozilla public license") && strings.Contains(text, "2.0"):
			return "MPL-2.0"
		case strings.Contains(text, "isc license"):
			return "ISC"
		case strings.Contains(text, "the unlicense") || strings.Contains(text, "public domain"):
			return "Unlicense"
		case strings.Contains(text, "redistribution and use in source and binary forms"):
			if strings.Contains(text, "neither the name") {
				return "BSD-3-Clause"
			}
			return "BSD-2-Clause"
		}
	}
	return ""
}
