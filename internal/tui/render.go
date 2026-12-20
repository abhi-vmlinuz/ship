package tui

import (
	"fmt"
	"strings"
)

// sgrBase is the app palette (256-color): soft text on a dark background.
// Painting it ourselves keeps the UI identical on light and dark terminals.
const sgrBase = "\x1b[38;5;252;48;5;234m"

type style string

const (
	styleBold   style = "\x1b[1m"
	styleDim    style = "\x1b[2m"
	styleHeader style = "\x1b[38;5;255;48;5;25m"
	styleSelect style = "\x1b[38;5;255;48;5;24m"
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
	}
	return m.viewDashboard(w, h)
}

func (m Model) header(w int) string {
	dirty := 0
	for _, p := range m.Projects {
		if p.Dirty {
			dirty++
		}
	}
	parts := []string{"ship " + m.Version, fmt.Sprintf("%d projects", len(m.Projects))}
	if dirty > 0 {
		parts = append(parts, fmt.Sprintf("%d dirty", dirty))
	}
	if m.Job != nil && m.Job.Running {
		parts = append(parts, fmt.Sprintf("job: %s %s", m.Job.Kind, m.Job.Step))
	} else if m.Job != nil {
		parts = append(parts, "job: idle")
	} else {
		parts = append(parts, "job: idle")
	}
	text := " " + strings.Join(parts, "  |  ")
	return m.paint(styleHeader, padRight(text, w))
}

func (m Model) footer(w int) string {
	var hint string
	switch {
	case m.Confirm != nil:
		hint = "y confirm  n cancel"
	case m.Filtering:
		hint = "filter: " + m.Filter + "  enter apply  esc cancel"
	case m.Screen == ScreenHelp:
		hint = "esc close"
	case m.Screen == ScreenLog:
		hint = "j/k scroll  G bottom  esc back"
	default:
		hint = "j/k move  / filter  r release  v verify  l log  ? help  q quit"
	}
	if m.Status != "" {
		hint = m.Status + "  |  " + hint
	}
	return m.paint(styleDim, truncate(hint, w))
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
	if row := 1 + m.Selected; row < len(left)-1 {
		left[row] = m.paint(styleSelect, left[row])
	}

	var right []string
	if m.Confirm != nil {
		lines := append([]string{m.Confirm.Title, ""}, m.Confirm.Lines...)
		lines = append(lines, "", "y confirm   n cancel")
		right = box("confirm", lines, rightW, bodyH)
	} else {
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

func (m Model) viewHelp(w, h int) string {
	rows := [][2]string{
		{"j / k, arrows", "move selection"},
		{"g / G", "first / last project"},
		{"/", "filter projects"},
		{"r", "release the selected project"},
		{"v", "verify its latest release"},
		{"l", "full-screen log"},
		{"?", "this help"},
		{"esc", "close modal or screen"},
		{"q / Ctrl-C", "quit"},
	}
	lines := []string{m.paint(styleHeader, padRight(" ship "+m.Version+"  keys", w)), ""}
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
