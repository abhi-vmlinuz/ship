package tui

import (
	"fmt"
	"strings"
)

// sgrBase is the app palette: soft text on a dark background. Painting it
// ourselves keeps the UI identical on light and dark terminals.
const sgrBase = "\x1b[38;5;252;48;5;234m"

type style string

const (
	styleBold    style = "\x1b[1m"
	styleDim     style = "\x1b[2m"
	styleHeader  style = "\x1b[38;5;255;48;5;25m"
	styleSelect  style = "\x1b[38;5;255;48;5;24m"
	styleGreen   style = "\x1b[38;5;114m"
	styleYellow  style = "\x1b[38;5;221m"
	styleRed     style = "\x1b[38;5;203m"
	styleCyan    style = "\x1b[38;5;81m"
	styleMagenta style = "\x1b[38;5;176m"
)

// paint applies a style and restores the base palette afterwards, so nothing
// depends on the terminal's own colors.
func (m Model) paint(st style, s string) string {
	if m.NoColor {
		return s
	}
	return string(st) + s + "\x1b[0m" + sgrBase
}

func runeLen(s string) int { return len([]rune(s)) }

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return string(r[:w])
}

func padRight(s string, w int) string {
	s = truncate(s, w)
	if n := runeLen(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

// box draws a bordered panel exactly w wide and at most h tall.
func box(title string, lines []string, w, h int) []string {
	if w < 4 || h < 2 {
		out := make([]string, 0, h)
		for i := 0; i < h && i < len(lines); i++ {
			out = append(out, truncate(lines[i], w))
		}
		return out
	}
	inner := w - 2
	titlePart := "┌ " + title + " "
	var head string
	if dashes := w - runeLen(titlePart) - 1; dashes < 0 {
		head = truncate(titlePart, w)
	} else {
		head = titlePart + strings.Repeat("─", dashes) + "┐"
	}
	out := []string{head}
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		out = append(out, "│"+padRight(line, inner)+"│")
	}
	out = append(out, "└"+strings.Repeat("─", inner)+"┘")
	return out
}

// styleRow paints a whole rendered row, after layout, so ANSI never disturbs
// the width math.
func (m Model) styleRow(lines []string, idx int, st style) {
	if idx >= 0 && idx < len(lines) {
		lines[idx] = m.paint(st, lines[idx])
	}
}

// View renders the whole screen at the model's size.
func (m Model) View() string {
	w, h := m.Width, m.Height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	switch m.Screen {
	case ScreenHelp:
		return m.viewHelp(w, h)
	case ScreenLog:
		return m.viewLog(w, h)
	case ScreenRun:
		return m.viewRun(w, h)
	case ScreenSettings:
		return m.viewSettings(w, h)
	case ScreenDoctor:
		return m.viewDoctor(w, h)
	}
	return m.viewDashboard(w, h)
}

func (m Model) header(w int) string {
	var parts []string
	parts = append(parts, "ship "+m.Version)
	switch m.Screen {
	case ScreenRun:
		if m.Run != nil {
			parts = append(parts, "release "+m.Run.Project, m.Run.Tag, "pipeline: "+runProgress(m.Run))
		}
	case ScreenSettings:
		parts = append(parts, "settings")
		if m.Settings != nil && m.Settings.Path != "" {
			parts = append(parts, m.Settings.Path)
		}
	case ScreenDoctor:
		parts = append(parts, "doctor")
	case ScreenLog:
		parts = append(parts, "logs")
	case ScreenHelp:
		parts = append(parts, "help")
	default:
		dirty := 0
		for _, p := range m.Projects {
			if p.Dirty {
				dirty++
			}
		}
		parts = append(parts, fmt.Sprintf("%d projects", len(m.Projects)))
		if dirty > 0 {
			parts = append(parts, fmt.Sprintf("%d dirty", dirty))
		}
		if row, ok := m.SelectedProject(); ok {
			parts = append(parts, "profile: "+row.Name+" "+row.Latest)
		}
	}
	if m.Job != nil && m.Job.Running {
		parts = append(parts, "job: "+m.Job.Kind+" "+m.Job.Step)
	} else {
		parts = append(parts, "job: idle")
	}
	text := " " + strings.Join(parts, "  |  ")
	return m.paint(styleHeader, padRight(text, w))
}

// runProgress summarizes a run as "3/7" or the failure.
func runProgress(r *RunView) string {
	done := 0
	for _, s := range r.Steps {
		switch s.Status {
		case "ok":
			done++
		case "failed":
			return "failed at " + s.Name
		}
	}
	return fmt.Sprintf("%d/%d", done, len(r.Steps))
}

func (m Model) footer(w int) string {
	var hint string
	switch {
	case m.Form != nil:
		hint = "j/k move  enter edit/toggle  R start  esc cancel"
	case m.Filtering:
		hint = "filter: " + m.Filter + "  enter apply  esc cancel"
	case m.Screen == ScreenHelp:
		hint = "esc close"
	case m.Screen == ScreenLog:
		hint = "j/k scroll  G bottom  esc back"
	case m.Screen == ScreenRun:
		hint = "esc back  x abort  l log"
	case m.Screen == ScreenSettings:
		hint = "j/k move  enter edit/toggle  w save  esc close"
	case m.Screen == ScreenDoctor:
		hint = "r re-check  esc back"
	default:
		hint = "j/k move  / filter  r release  v verify  s settings  d doctor  ? help  q quit"
	}
	if m.Status != "" {
		hint = m.Status + "  |  " + hint
	}
	return m.paint(styleDim, truncate(hint, w))
}

// stepMarker is the ASCII status marker for a step or target.
func stepMarker(status string) string {
	switch status {
	case "ok":
		return "[ok]"
	case "running":
		return "[>>]"
	case "failed":
		return "[!!]"
	case "queued":
		return "[--]"
	default:
		return "[--]"
	}
}

func (m Model) projectLines(width int) []string {
	var out []string
	for i, p := range m.FilteredProjects() {
		mark := " "
		if p.Dirty {
			mark = "!"
		}
		prefix := "  "
		if i == m.Selected {
			prefix = "> "
		}
		nameW := width - 11
		if nameW < 4 {
			nameW = 4
		}
		text := prefix + padRight(truncate(p.Name, nameW), nameW) + " " + padRight(p.Latest, 6) + " " + mark
		out = append(out, padRight(truncate(text, width), width))
	}
	if len(out) == 0 {
		out = append(out, "(no projects)")
	}
	return out
}

func (m Model) selectedTitle() string {
	if p, ok := m.SelectedProject(); ok {
		return p.Name
	}
	return "project"
}

func (m Model) logTail(n int) []string {
	if n <= 0 {
		return nil
	}
	start := len(m.Log) - n
	if start < 0 {
		start = 0
	}
	return m.Log[start:]
}

func (m Model) formLines() []string {
	var out []string
	for _, f := range m.Form.Fields {
		val := f.Value
		if f.Kind == "toggle" {
			if f.Bool {
				val = "on"
			} else {
				val = "off"
			}
		}
		out = append(out, padRight(truncate(f.Label, 22), 22)+"  "+truncate(val, 40))
	}
	return out
}

func (m Model) viewDashboard(w, h int) string {
	bodyH := h - 2
	if bodyH < 3 {
		bodyH = 3
	}
	leftW := 26
	if w < 70 {
		leftW = w / 3
	}
	if leftW < 12 {
		leftW = 12
	}
	rightW := w - leftW
	left := box("projects", m.projectLines(leftW-4), leftW, bodyH)
	m.styleRow(left, 1+m.Selected, styleSelect)

	var right []string
	switch {
	case m.Form != nil:
		fb := box(m.Form.Title, m.formLines(), rightW, bodyH)
		m.styleRow(fb, 1+m.Form.Selected, styleSelect)
		right = fb
	default:
		detailH := bodyH / 2
		logH := bodyH - detailH
		right = append(right, box(m.selectedTitle(), m.Detail, rightW, detailH)...)
		right = append(right, box("log", m.logTail(logH-2), rightW, logH)...)
	}

	lines := []string{m.header(w)}
	for i := 0; i < bodyH; i++ {
		// Box lines are already exact width; re-padding would truncate
		// styled lines by rune count, ANSI included.
		l := padRight("", leftW)
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			l += right[i]
		}
		lines = append(lines, l)
	}
	lines = append(lines, m.footer(w))
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewRun(w, h int) string {
	lines := []string{m.header(w)}
	bodyH := h - 2
	if bodyH < 3 {
		bodyH = 3
	}
	leftW := w * 2 / 5
	if leftW < 24 {
		leftW = 24
	}
	rightW := w - leftW
	topH := bodyH / 2
	bottomH := bodyH - topH

	var steps []string
	if m.Run != nil {
		for _, s := range m.Run.Steps {
			line := fmt.Sprintf("%s %-9s %-8s %s", stepMarker(s.Status), s.Name, s.Status, s.Detail)
			steps = append(steps, strings.TrimRight(line, " "))
		}
	}
	left := box("pipeline steps", steps, leftW, topH)
	var ctxLines []string
	if m.Run != nil {
		ctxLines = m.Run.Context
	}
	left = append(left, box("context", ctxLines, leftW, bottomH)...)

	var targets []string
	if m.Run != nil {
		targets = append(targets, fmt.Sprintf("%-14s %-7s %s", "TARGET", "STATUS", "ARTIFACT"))
		for _, t := range m.Run.Targets {
			targets = append(targets, fmt.Sprintf("%-14s %-7s %s", truncate(t.Name, 14), t.Status, t.Artifact))
		}
	}
	right := box("build targets", targets, rightW, topH)
	var arts []string
	if m.Run != nil {
		for _, a := range m.Run.Artifacts {
			arts = append(arts, a)
		}
	}
	right = append(right, box("artifacts", arts, rightW, bottomH)...)

	mainH := bodyH - 7
	if mainH < 3 {
		mainH = 3
	}
	for i := 0; i < mainH; i++ {
		l := padRight("", leftW)
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			l += right[i]
		}
		lines = append(lines, l)
	}
	logH := bodyH - mainH
	logW := w * 3 / 5
	notesW := w - logW
	var notesLines []string
	if m.Run != nil {
		notesLines = m.Run.Notes
	}
	logBox := box("live logs", m.logTail(logH-2), logW, logH)
	notesBox := box("release notes", notesLines, notesW, logH)
	for i := 0; i < logH; i++ {
		lines = append(lines, logBox[i]+notesBox[i])
	}
	lines = append(lines, m.footer(w))
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewSettings(w, h int) string {
	lines := []string{m.header(w)}
	bodyH := h - 2
	if m.Settings == nil {
		lines = append(lines, "loading settings...")
		lines = append(lines, m.footer(w))
		return strings.Join(lines, "\n")
	}
	var rows []string
	for i, f := range m.Settings.Fields {
		prefix := "  "
		if i == m.Settings.Selected {
			prefix = "> "
		}
		rows = append(rows, prefix+padRight(f.Label, 24)+"  "+f.Value)
	}
	b := box("settings", rows, w, bodyH)
	m.styleRow(b, 1+m.Settings.Selected, styleSelect)
	lines = append(lines, b...)
	lines = append(lines, m.footer(w))
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewDoctor(w, h int) string {
	lines := []string{m.header(w)}
	bodyH := h - 2
	var rows []string
	for _, c := range m.Doctor {
		rows = append(rows, fmt.Sprintf("%-7s %-30s %s", c.Status, c.Check, c.Detail))
	}
	if len(rows) == 0 {
		rows = append(rows, "checking...")
	}
	lines = append(lines, box("doctor", rows, w, bodyH)...)
	lines = append(lines, m.footer(w))
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewHelp(w, h int) string {
	rows := [][2]string{
		{"j / k, arrows", "move selection"},
		{"g / G", "first / last project"},
		{"/", "filter projects"},
		{"r", "release options (bump, tag, targets, draft, dry-run, ...)"},
		{"V", "set the version of the selected project"},
		{"v", "verify its latest release"},
		{"s", "settings: edit global and project config"},
		{"d", "doctor: environment checks"},
		{"l", "full-screen log"},
		{"?", "this help"},
		{"esc", "close modal or screen"},
		{"q / Ctrl-C", "quit"},
	}
	lines := []string{m.paint(styleHeader, padRight(" help", w)), ""}
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf("  %s%s", padRight(r[0], 16), r[1]))
	}
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	lines = append(lines, m.footer(w))
	return strings.Join(lines[:h], "\n")
}

func (m Model) viewLog(w, h int) string {
	header := fmt.Sprintf(" log  %d lines  at %d", len(m.Log), m.LogScroll)
	lines := []string{m.paint(styleHeader, padRight(header, w))}
	visible := h - 2
	if visible < 1 {
		visible = 1
	}
	end := m.LogScroll
	if end > len(m.Log) {
		end = len(m.Log)
	}
	start := end - visible
	if start < 0 {
		start = 0
	}
	for _, l := range m.Log[start:end] {
		lines = append(lines, truncate(l, w))
	}
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	lines = append(lines, m.footer(w))
	return strings.Join(lines[:h], "\n")
}
