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
		pre := ""
		if p, err := config.LoadProject(path); err == nil {
			row.Name, row.Forge, row.Targets = p.Name, p.Forge, p.Build.Targets
			row.Formats = p.Package.EffectiveFormats()
			row.Adapter = p.Build.Adapter
			row.Asset = p.Build.Asset
			row.Prerelease = p.Prerelease
			for _, c := range p.Components {
				row.Components = append(row.Components, c.Name)
			}
			pre = p.Prerelease
		}
		if st, err := detect.Repo(path); err == nil {
			row.Tags = append([]string(nil), st.Tags...)
			row.Latest = release.LatestTag(st.Tags)
			row.Dirty = st.Dirty
			if row.Forge == "" || row.Forge == "?" {
				row.Forge = st.Forge
			}
			if row.Name == "" {
				row.Name = st.Name
			}
		} else {
			row.Err = err.Error()
		}
		if row.Name == "" {
			row.Name = filepath.Base(path)
		}
		if next, err := release.NextTagPre(row.Latest, "patch", pre); err == nil {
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
	r := NewRunViewWith(row.Name, row.NextTag, row.Targets, nil, row.Asset, row.Components)
	r.PrevTag = row.Latest
	r.Forge = row.Forge
	r.Adapter = row.Adapter
	r.Asset = row.Asset
	r.Formats = row.Formats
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
	hasJournal := path != ""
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
					case pipeline.StatusSkipped:
						r.Steps[i].Status = "skipped"
						r.Steps[i].Detail = st.Detail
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
		matched := matchingTargetArtifacts(r.Artifacts, r.Targets[i].Name, r.Asset)
		if len(matched) > 0 {
			r.Targets[i].Status = "ok"
			r.Targets[i].Progress = 100
			r.Targets[i].Artifact = strings.Join(matched, ",")
			continue
		}
		if hasJournal {
			// The release journal records what was actually built. A configured
			// target with no matching asset was skipped for this release, not
			// left queued forever.
			r.Targets[i].Status = "skipped"
			r.Targets[i].Progress = 0
			r.Targets[i].Artifact = "not built"
			continue
		}
		if r.Tag != "" {
			if r.Asset == "flat" {
				names := row.Components
				if len(names) == 0 {
					names = []string{row.Name}
				}
				var expected []string
				for _, n := range names {
					arch := expectedFlatName(n, r.Targets[i].Name)
					expected = append(expected, arch)
					ar := r.ensureArtifactRow(arch)
					if ar.Status == "" {
						ar.Status = "pending"
						ar.Note = "queued"
					}
				}
				r.Targets[i].Artifact = strings.Join(expected, ",")
			} else {
				arch := expectedArchiveName(row.Name, r.Tag, r.Targets[i].Name)
				r.Targets[i].Artifact = arch
				ar := r.ensureArtifactRow(arch)
				if ar.Status == "" {
					ar.Status = "pending"
					ar.Note = "queued"
				}
			}
		}
	}
	// Seed queued rows for configured native formats, then apply the journal's
	// actual package assets to them without creating duplicate rows.
	r.SeedFormats(row.Targets)
	for _, a := range r.Artifacts {
		if strings.HasSuffix(a, ".deb") || strings.HasSuffix(a, ".rpm") || strings.HasSuffix(a, ".xbps") {
			label := formatLabelForArtifact(a)
			updated := false
			for i := range r.Targets {
				if r.Targets[i].Name == label {
					r.Targets[i].Status = "ok"
					r.Targets[i].Progress = 100
					r.Targets[i].Artifact = a
					updated = true
					break
				}
			}
			if !updated {
				r.Targets = append(r.Targets, TargetRow{
					Name: label, Status: "ok", Progress: 100, Artifact: a,
				})
			}
		}
	}
	if hasJournal {
		for i := range r.Targets {
			if r.Targets[i].Status == "queued" {
				r.Targets[i].Status = "skipped"
				r.Targets[i].Progress = 0
				r.Targets[i].Artifact = "not built"
			}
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

// matchingTargetArtifacts returns journal assets belonging to one build target.
func matchingTargetArtifacts(artifacts []string, target, asset string) []string {
	var out []string
	osName, arch, ok := strings.Cut(target, "/")
	if !ok {
		return nil
	}
	if asset == "flat" {
		suffix := "-" + osName + "-" + arch
		for _, a := range artifacts {
			if strings.HasSuffix(a, suffix) {
				out = append(out, a)
			}
		}
		return out
	}
	osArch := osName + "_" + arch
	for _, a := range artifacts {
		if strings.Contains(a, "_"+osArch+".tar.gz") {
			out = append(out, a)
		}
	}
	return out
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
		case pipeline.StatusDone, pipeline.StatusSkipped:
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
	if p.Build.Asset != "" {
		lines = append(lines, "asset    "+p.Build.Asset)
	}
	if p.Prerelease != "" {
		lines = append(lines, "pre      "+p.Prerelease+"  (use --stable to graduate)")
	}
	lines = append(lines, fmt.Sprintf("latest   %s  next %s", row.Latest, row.NextTag))
	for _, c := range p.Components {
		line := fmt.Sprintf("component %s (%s, %s)", c.Name, c.Path, c.Adapter)
		if len(c.Bins) > 0 {
			line += " bins " + strings.Join(c.Bins, ",")
		}
		lines = append(lines, line)
	}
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
