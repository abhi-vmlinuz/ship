package tui

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// sgrBase is the app palette: crisp light slate text on a deep charcoal-navy
// background so the dashboard looks sharp on both dark and light terminals.
const sgrBase = "\x1b[38;5;252;48;5;233m"

type style string

const (
	styleBold    style = "\x1b[1m"
	styleDim     style = "\x1b[2m"
	styleHeader  style = "\x1b[38;5;255;48;5;235m"
	styleSelect  style = "\x1b[38;5;255;48;5;24m"
	styleBorder  style = "\x1b[38;5;240m"
	styleActive  style = "\x1b[38;5;81m"
	styleTitle   style = "\x1b[1;38;5;255m"
	styleWhite   style = "\x1b[38;5;255m"
	styleMuted   style = "\x1b[38;5;244m"
	styleGreen   style = "\x1b[38;5;114m"
	styleYellow  style = "\x1b[38;5;221m"
	styleRed     style = "\x1b[38;5;203m"
	styleCyan    style = "\x1b[38;5;81m"
	styleMagenta style = "\x1b[38;5;176m"
	styleKey     style = "\x1b[1;38;5;255m"
)

// shipLogoASCII is a compact terminal rendering of assets/ship-logo.svg:
// rounded hexagon badge with the artifact stack, bridge, hull and waterline.
var shipLogoASCII = []string{
	"    ▄▄▄▄▄▄▄",
	"  ▄█▀▀▀▀▀▀▀█▄",
	" ██  ▄█▄  ██",
	" ██▄█████▄██",
	"  ▀█▄▄▄▄▄█▀",
	"    ▀▀▀▀▀",
}

var visAnsiRE = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

// paint applies a style from the active theme and restores the base palette afterwards.
func (m Model) paint(st style, s string) string {
	if m.NoColor || s == "" {
		return s
	}
	return m.styleSeq(st) + s + "\x1b[0m" + m.baseSGR()
}

func runeLen(s string) int { return len([]rune(s)) }

func visLen(s string) int { return len([]rune(visAnsiRE.ReplaceAllString(s, ""))) }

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

// truncVis truncates s to at most w visible runes while keeping ANSI escape
// sequences intact and closing any active sequence cleanly.
func (m Model) truncVis(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if visLen(s) <= w {
		return s
	}
	var b strings.Builder
	vis := 0
	hasAnsi := false
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			if loc := visAnsiRE.FindStringIndex(s[i:]); loc != nil && loc[0] == 0 {
				b.WriteString(s[i : i+loc[1]])
				i += loc[1]
				hasAnsi = true
				continue
			}
		}
		if vis >= w {
			break
		}
		r := []rune(s[i:])[0]
		b.WriteRune(r)
		i += len(string(r))
		vis++
	}
	if hasAnsi {
		b.WriteString("\x1b[0m")
		b.WriteString(m.baseSGR())
	}
	return b.String()
}

func padRight(s string, w int) string {
	s = truncate(s, w)
	if n := runeLen(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func (m Model) padVis(s string, w int) string {
	s = m.truncVis(s, w)
	if n := visLen(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

// roundBox draws a rounded-border panel exactly w visible columns wide and h
// rows tall, supporting ANSI-styled content lines and optional centered titles.
func (m Model) roundBox(title string, lines []string, w, h int, borderSt, titleSt style, centered bool) []string {
	if w < 4 || h < 2 {
		out := make([]string, 0, h)
		for i := 0; i < h && i < len(lines); i++ {
			out = append(out, m.truncVis(lines[i], w))
		}
		return out
	}
	inner := w - 2
	var head string
	if title == "" {
		head = m.paint(borderSt, "╭"+strings.Repeat("─", inner)+"╮")
	} else {
		label := " " + title + " "
		if visLen(label) > inner-2 {
			label = " " + truncate(title, inner-4) + " "
		}
		lw := visLen(label)
		if centered {
			rem := inner - lw
			left := rem / 2
			right := rem - left
			head = m.paint(borderSt, "╭"+strings.Repeat("─", left)) +
				m.paint(titleSt, label) +
				m.paint(borderSt, strings.Repeat("─", right)+"╮")
		} else {
			right := inner - lw - 1
			if right < 0 {
				right = 0
			}
			head = m.paint(borderSt, "╭─") +
				m.paint(titleSt, label) +
				m.paint(borderSt, strings.Repeat("─", right)+"╮")
		}
	}
	out := []string{head}
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		out = append(out, m.paint(borderSt, "│")+m.padVis(line, inner)+m.paint(borderSt, "│"))
	}
	out = append(out, m.paint(borderSt, "╰"+strings.Repeat("─", inner)+"╯"))
	return out
}

// box keeps simple ASCII-ish styled panels for compact views and forms.
func box(title string, lines []string, w, h int) []string {
	m := Model{NoColor: true}
	return m.roundBox(title, lines, w, h, "", "", false)
}

func (m Model) styleRow(lines []string, idx int, st style) {
	if idx >= 0 && idx < len(lines) {
		lines[idx] = m.paint(st, visAnsiRE.ReplaceAllString(lines[idx], ""))
	}
}

func spinnerGlyph(frame int) string {
	frames := []string{"|", "/", "-", "\\"}
	if frame < 0 {
		frame = 0
	}
	return frames[frame%len(frames)]
}

func fmtDuration(d time.Duration) string {
	if d <= 0 {
		return "--"
	}
	if d < 100*time.Millisecond {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func (m Model) renderBar(pct, width int, status string) string {
	if width < 4 {
		return ""
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := (pct * width) / 100
	switch status {
	case "ok":
		return m.paint(styleGreen, "["+strings.Repeat("=", width)+"]")
	case "failed":
		if filled == 0 {
			filled = 1
		}
		if filled > width {
			filled = width
		}
		return m.paint(styleRed, "["+strings.Repeat("X", filled)) + m.paint(styleMuted, strings.Repeat(".", width-filled)) + m.paint(styleRed, "]")
	case "building":
		if filled == 0 {
			filled = 1
		}
		if filled >= width {
			return m.paint(styleCyan, "["+strings.Repeat("=", width-1)+">]")
		}
		bar := strings.Repeat("=", filled-1) + ">"
		dots := strings.Repeat(".", width-filled)
		return m.paint(styleCyan, "["+bar) + m.paint(styleMuted, dots) + m.paint(styleCyan, "]")
	default:
		return m.paint(styleMuted, "["+strings.Repeat(".", width)+"]")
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
	case ScreenSettings:
		return m.viewSettings(w, h)
	case ScreenDoctor:
		return m.viewDoctor(w, h)
	case ScreenHistory:
		return m.viewHistory(w, h)
	case ScreenOnboard:
		return m.viewOnboard(w, h)
	}
	return m.viewDashboard(w, h)
}

func (m Model) header(w int) string {
	var parts []string
	parts = append(parts, "ship "+m.Version)
	switch m.Screen {
	case ScreenSettings:
		parts = append(parts, "settings")
		if m.Settings != nil && m.Settings.Path != "" {
			parts = append(parts, m.Settings.Path)
		}
	case ScreenDoctor:
		parts = append(parts, "doctor")
	case ScreenHistory:
		parts = append(parts, "history")
	case ScreenOnboard:
		parts = append(parts, "onboarding")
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

func (m Model) dashboardHeader(w int) []string {
	title := m.paint(styleTitle, "SHIP "+m.Version)
	sep := m.paint(styleMuted, " | ")
	parts := []string{title, m.paint(styleWhite, "Release Dashboard")}

	if row, ok := m.SelectedProject(); ok {
		projText := "Project: " + m.paint(styleCyan, row.Name)
		if row.Dirty {
			projText += " " + m.paint(styleYellow, "(dirty)")
		}
		parts = append(parts, projText)

		if m.Run != nil && (m.Run.PrevTag != "" || m.Run.Tag != "") {
			ver := m.Run.Tag
			if m.Run.PrevTag != "" && m.Run.Tag != "" && m.Run.PrevTag != m.Run.Tag {
				ver = m.Run.PrevTag + " -> " + m.Run.Tag
			}
			if m.Run.Bump != "" {
				ver += " (" + m.Run.Bump + ")"
			}
			parts = append(parts, "Target: "+m.paint(styleWhite, ver))
		} else if row.Latest != "" {
			parts = append(parts, "Latest: "+m.paint(styleWhite, row.Latest))
		}
	}

	if m.Job != nil && m.Job.Running {
		parts = append(parts, "Runner: "+m.paint(styleYellow, spinnerGlyph(m.AnimFrame)+" Pipeline active"))
	} else if m.Run != nil && m.Run.Err != nil {
		parts = append(parts, "Runner: "+m.paint(styleRed, "Failed"))
	} else if m.Run != nil && m.Run.Done {
		parts = append(parts, "Runner: "+m.paint(styleGreen, "Complete"))
	} else {
		parts = append(parts, "Runner: "+m.paint(styleMuted, "Idle"))
	}

	if m.Run != nil && m.Run.DryRun {
		parts = append(parts, "Mode: "+m.paint(styleCyan, "Dry Run"))
	} else {
		parts = append(parts, "Mode: "+m.paint(styleWhite, "Interactive"))
	}

	if m.Run != nil && !m.Run.Started.IsZero() {
		parts = append(parts, "Time: "+m.paint(styleWhite, fmtDuration(m.Run.Elapsed(time.Now()))))
	}
	if m.UpdateInfo.Available {
		parts = append(parts, "Update: "+m.paint(styleYellow, m.UpdateInfo.Latest+" available"))
	}

	line := " " + strings.Join(parts, sep)
	return m.roundBox("", []string{line}, w, 3, styleBorder, styleTitle, false)
}

func (m Model) updateBanner(w int) []string {
	if !m.UpdateInfo.Available {
		return nil
	}
	current := m.Version
	if current == "" {
		current = m.UpdateInfo.Current
	}
	line1 := " " + m.paint(styleGreen, m.UpdateInfo.Latest) + m.paint(styleWhite, " is available (running "+current+")")
	line2 := " " + m.paint(styleCyan, "Press [s] -> Update -> Install Available Update") + m.paint(styleMuted, "  |  or run: ship update")
	return m.roundBox("UPDATE AVAILABLE", []string{line1, line2}, w, 4, styleYellow, styleYellow, true)
}

func sanitizeSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}

func (m Model) dashboardFooter(w int) []string {
	k := func(key, label string) string {
		return m.paint(styleCyan, "["+key+"]") + " " + m.paint(styleMuted, label)
	}
	var items []string
	switch {
	case m.ShowThemes:
		items = []string{k("j/k", "Preview"), k("Enter", "Apply"), k("Esc/t", "Cancel")}
	case m.ShowProjects:
		items = []string{k("j/k", "Move"), k("Enter", "Select"), k("/", "Filter"), k("Esc/p", "Close")}
	case m.Form != nil && m.Form.Picker != nil:
		items = []string{k("j/k", "Move"), k("space", "Toggle"), k("Enter", "Apply"), k("Esc", "Cancel")}
	case m.Form != nil && m.Form.Fields != nil && m.Form.Selected >= 0 && m.Form.Selected < len(m.Form.Fields) && m.Form.Fields[m.Form.Selected].Kind == "choice":
		items = []string{k("j/k", "Move"), k("←/→", "Change"), k("Enter", "Choose"), k("R", "Start Release"), k("Esc", "Cancel")}
	case m.Form != nil:
		items = []string{k("j/k", "Move"), k("←/→", "Change"), k("Enter", "Edit/Toggle"), k("R", "Start Release"), k("Esc", "Cancel")}
	case m.Filtering:
		line := " " + m.paint(styleCyan, "filter: ") + m.paint(styleWhite, m.Filter) + "   " + k("Enter", "Apply") + "   " + k("Esc", "Cancel")
		return m.roundBox("", []string{line}, w, 3, styleActive, styleTitle, false)
	default:
		if m.Job != nil && m.Job.Running {
			items = append(items, m.paint(styleRed, "[x]")+" "+m.paint(styleWhite, "Abort"))
		}
		if w < 116 {
			items = append(items,
				k("r", "Release"),
				k("a", "Edit"),
				k("p", "Projects"),
				k("v", "Verify"),
				k("l", "Logs"),
				k("s", "Config"),
				k("d", "Doctor"),
				k("?", "Help"),
				k("q", "Quit"),
			)
		} else {
			items = append(items,
				k("r", "Release"),
				k("a", "Edit Release"),
				k("p", "Projects"),
				k("v", "Verify"),
				k("l", "Full Log"),
				k("V", "Version"),
				k("s", "Settings"),
				k("d", "Doctor"),
				k("?", "Help"),
				k("q", "Quit"),
			)
		}
	}
	sep := "  "
	if w < 116 {
		sep = " "
	}
	line := " " + strings.Join(items, sep)
	if m.Status != "" {
		status := sanitizeSingleLine(m.Status)
		maxSt := w / 2
		if maxSt < 24 {
			maxSt = 24
		}
		line = " " + m.paint(styleYellow, truncate(status, maxSt)) + m.paint(styleMuted, " │ ") + strings.Join(items, sep)
	}
	return m.roundBox("", []string{line}, w, 3, styleBorder, styleTitle, false)
}

// runProgress summarizes a run as "3/7" or the failure.
func runProgress(r *RunView) string {
	if r == nil {
		return "0/7"
	}
	done := 0
	for _, s := range r.Steps {
		switch s.Status {
		case "ok", "skipped":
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
	case m.Form != nil && m.Form.FileBrowser != nil:
		hint = "[j/k] move | [enter] open/select | [h/bs] up | [esc] cancel"
	case m.Form != nil && m.Form.Picker != nil:
		if m.Form.Picker.Multi {
			hint = "[j/k] move | [space] toggle | [enter] apply | [esc] cancel"
		} else {
			hint = "[j/k] move | [enter] select | [esc] cancel"
		}
	case m.Form != nil && m.Form.Editing:
		hint = "EDITING: type value | [enter] apply | [esc] cancel"
	case m.Form != nil:
		action := "start"
		switch m.Form.Action {
		case "attach":
			action = "attach"
		case "version":
			action = "apply"
		case "add":
			action = "add"
		case "scan":
			action = "scan"
		case "init":
			action = "init"
		}
		fieldHint := "[enter] edit"
		if m.Form.Selected >= 0 && m.Form.Selected < len(m.Form.Fields) {
			switch m.Form.Fields[m.Form.Selected].Kind {
			case "toggle":
				fieldHint = "[←/→/space/enter] toggle"
			case "choice":
				fieldHint = "[←/→] change | [enter] dropdown | [space] cycle"
			case "multiselect":
				fieldHint = "[enter] choose"
			case "file":
				fieldHint = "[enter] browse"
			case "readonly":
				fieldHint = "locked (edit in Settings)"
			}
		}
		hint = fmt.Sprintf("[j/k] move | %s | [R] %s | [esc] cancel", fieldHint, action)
	case m.Filtering:
		hint = "filter: " + m.Filter + " | [enter] apply | [esc] cancel"
	case m.Screen == ScreenHelp:
		hint = "[esc] close"
	case m.Screen == ScreenLog:
		hint = "[j/k] scroll | [G] bottom | [esc] back"
	case m.Screen == ScreenSettings:
		if m.Settings != nil && m.Settings.Picker != nil {
			if m.Settings.Picker.Multi {
				hint = "[j/k] move | [space] toggle | [enter] apply | [esc] cancel"
			} else {
				hint = "[j/k] move | [enter] select | [esc] cancel"
			}
		} else if m.Settings != nil && m.Settings.Editing {
			hint = "EDITING: type value | [enter] apply | [esc] cancel"
		} else if m.Settings != nil && !m.Settings.FocusRight {
			hint = "[j/k] category | [l/enter] open"
			if m.Settings.Dirty {
				hint += " | [w] save"
			}
			hint += " | [esc] back"
		} else if m.Settings != nil {
			fieldHint := "[←] pane | [enter] edit"
			cf := m.Settings.CategoryFields()
			if m.Settings.Selected >= 0 && m.Settings.Selected < len(cf) {
				switch cf[m.Settings.Selected].Kind {
				case "choice":
					fieldHint = "[←/→/space/enter] change"
				case "toggle":
					fieldHint = "[←/→/space/enter] toggle"
				case "select", "multiselect":
					fieldHint = "[←] pane | [enter] choose"
				case "action":
					fieldHint = "[←] pane | [enter] run"
				}
			}
			hint = "[h/l/tab] pane | [j/k] move | " + fieldHint
			if m.Settings.Dirty {
				hint += " | [w] save"
			}
			hint += " | [esc] back"
		} else {
			hint = "[h/l/tab] pane | [j/k] move | [enter] edit/run | [esc] back"
		}
	case m.Screen == ScreenDoctor:
		hint = "[r] re-check | [esc] back"
	case m.Screen == ScreenHistory:
		hint = "[r] refresh | [esc] back"
	case m.Screen == ScreenOnboard:
		if m.OnboardBusy {
			hint = "creating signing key..."
		} else {
			hint = "[enter] create signing key | [q] quit"
		}
	default:
		if m.Job != nil && m.Job.Running {
			hint = "[x] abort | "
		}
		if w < 90 {
			hint += "j/k | / filter | r release | a edit | v verify | s cfg | ? help | q quit"
		} else {
			hint += "[j/k] move | [/] filter | [r] release | [a] edit release | [v] verify | [s] settings | [d] doctor | [?] help | [q] quit"
		}
	}
	if m.Status != "" {
		hint = sanitizeSingleLine(m.Status) + " | " + hint
	}
	return m.paint(styleDim, truncate(hint, w))
}

func stepMarker(status string) string {
	switch status {
	case "ok":
		return "[ok]"
	case "running":
		return "[>>]"
	case "failed":
		return "[!!]"
	case "skipped":
		return "[SKIP]"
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

func (m Model) styledLogTail(n, width int) []string {
	if n <= 0 {
		return nil
	}
	start := len(m.Log) - n
	if start < 0 {
		start = 0
	}
	if len(m.Log) == 0 {
		return []string{m.paint(styleMuted, "  (waiting for pipeline logs...)")}
	}
	out := make([]string, 0, len(m.Log)-start)
	for i := start; i < len(m.Log); i++ {
		line := m.Log[i]
		ts := ""
		if i < len(m.LogTimes) && m.LogTimes[i] != "" {
			ts = m.paint(styleMuted, m.LogTimes[i]) + " "
		}
		styled := line
		switch {
		case strings.Contains(line, "failed"):
			styled = m.paint(styleRed, line)
		case strings.HasPrefix(line, "["):
			if idx := strings.IndexByte(line, ']'); idx > 0 {
				tag := line[:idx+1]
				rest := line[idx+1:]
				if strings.Contains(rest, " ok") {
					styled = m.paint(styleGreen, tag) + m.paint(styleWhite, rest)
				} else {
					styled = m.paint(styleCyan, tag) + m.paint(styleWhite, rest)
				}
			}
		case strings.HasPrefix(line, "built ") || strings.HasPrefix(line, "packaged ") || strings.HasPrefix(line, "signed "):
			styled = m.paint(styleGreen, line)
		case strings.HasPrefix(line, "would "):
			styled = m.paint(styleCyan, line)
		default:
			styled = m.paint(styleWhite, line)
		}
		out = append(out, " "+m.truncVis(ts+styled, width-2))
	}
	return out
}

func (m Model) formLines(innerW int) []string {
	var out []string
	for i, f := range m.Form.Fields {
		isSel := i == m.Form.Selected
		val := f.Value
		switch f.Kind {
		case "toggle":
			if f.Bool {
				val = "[ ON ]"
			} else {
				val = "[ OFF ]"
			}
		case "choice":
			if val == "" {
				val = "(default)"
			}
			val = "[ " + val + " v ]"
		case "readonly":
			if val == "" {
				val = "(default)"
			}
			if innerW < 88 {
				val += "  (locked)"
			} else {
				val += "  (locked - edit in Preferences)"
			}
		case "multiselect":
			if val == "" {
				val = "(default)"
			}
			val = "[ " + val + " v ]"
		case "file":
			if val == "" {
				val = "[ browse... ]"
			} else {
				val = val + "  [ browse ]"
			}
		case "text":
			if isSel && m.Form.Editing {
				val = val + "_  [EDITING]"
			} else if val == "" && f.Placeholder != "" {
				val = f.Placeholder
			}
		}
		prefix := "  "
		if isSel {
			prefix = "> "
		}
		line := prefix + padRight(truncate(f.Label, 24), 24) + "  " + val
		if isSel {
			out = append(out, m.paint(styleSelect, padRight(line, innerW)))
		} else if f.Kind == "readonly" {
			out = append(out, "  "+m.paint(styleMuted, padRight(truncate(f.Label, 24), 24))+"  "+m.paint(styleMuted, truncate(val, innerW-30)))
		} else if f.Kind == "file" {
			out = append(out, "  "+m.paint(styleWhite, padRight(truncate(f.Label, 24), 24))+"  "+m.paint(styleCyan, truncate(val, innerW-30)))
		} else {
			out = append(out, "  "+m.paint(styleWhite, padRight(truncate(f.Label, 24), 24))+"  "+m.paint(styleWhite, truncate(val, innerW-30)))
		}
	}
	if m.Form.Picker != nil {
		pk := m.Form.Picker
		var pRows []string
		for pi, opt := range pk.Options {
			box := "[ ] "
			if pk.Multi {
				if opt.Selected {
					box = "[x] "
				}
			} else if opt.Selected {
				box = "(*) "
			} else {
				box = "( ) "
			}
			marker := "  "
			if pi == pk.Cursor {
				marker = "> "
			}
			line := " " + marker + box + padRight(opt.Value, 14) + " " + opt.Hint
			if pi == pk.Cursor {
				pRows = append(pRows, m.paint(styleSelect, padRight(line, innerW-4)))
			} else {
				st := styleWhite
				if opt.Selected {
					st = styleCyan
				}
				pRows = append(pRows, m.paint(st, truncate(line, innerW-4)))
			}
		}
		out = append(out, "")
		pw := innerW - 4
		if pw > 62 {
			pw = 62
		}
		for _, pl := range m.roundBox(pk.Title, pRows, pw, len(pRows)+2, styleActive, styleTitle, false) {
			out = append(out, " "+pl)
		}
	}
	if m.Form.Editing && m.Form.Selected >= 0 && m.Form.Selected < len(m.Form.Fields) {
		fl := m.Form.Fields[m.Form.Selected]
		out = append(out, "")
		out = append(out, " "+m.paint(styleBorder, strings.Repeat("─", innerW-2)))
		out = append(out, m.paint(styleActive, " EDIT "+fl.Label+": ")+m.paint(styleTitle, fl.Value+"_"))
		out = append(out, m.paint(styleMuted, "  Press Enter to apply, Esc to cancel"))
	}
	return out
}

func (m Model) fileBrowserLines(fb *FileBrowser, innerW, innerH int) []string {
	var out []string
	hdr := " --- " + truncate(fb.Dir, innerW-10) + " ---"
	out = append(out, m.paint(styleTitle, hdr))
	if fb.Err != "" {
		out = append(out, m.paint(styleRed, "  error: "+fb.Err))
		return out
	}
	if len(fb.Entries) == 0 {
		out = append(out, m.paint(styleMuted, "  (empty directory)"))
		return out
	}
	avail := innerH - 2
	if avail < 1 {
		avail = 1
	}
	start := 0
	if fb.Cursor >= avail {
		start = fb.Cursor - avail + 1
	}
	end := start + avail
	if end > len(fb.Entries) {
		end = len(fb.Entries)
	}
	for i := start; i < end; i++ {
		e := fb.Entries[i]
		isSel := i == fb.Cursor
		sizeCol := "          "
		name := e.Name
		if e.IsDir {
			name = "/" + e.Name
		} else {
			sizeCol = " " + fmtHumanSize(e.Size)
		}
		if isSel {
			line := sizeCol + " | " + name
			out = append(out, m.paint(styleSelect, padRight(line, innerW)))
		} else if e.IsDir {
			out = append(out, m.paint(styleMuted, sizeCol)+" "+m.paint(styleBorder, "|")+" "+m.paint(styleCyan, truncate(name, innerW-14)))
		} else {
			out = append(out, m.paint(styleYellow, sizeCol)+" "+m.paint(styleBorder, "|")+" "+m.paint(styleWhite, truncate(name, innerW-14)))
		}
	}
	return out
}

func (m Model) stepLines() []string {
	if m.Run == nil {
		return []string{"(no release yet)"}
	}
	var out []string
	for _, s := range m.Run.Steps {
		out = append(out, strings.TrimRight(fmt.Sprintf("%s %-9s %s", stepMarker(s.Status), s.Name, s.Detail), " "))
	}
	return out
}

func (m Model) richStepLines(innerW, innerH int) []string {
	if m.Run == nil {
		return []string{
			"",
			m.paint(styleMuted, "  No release loaded for this project."),
			m.paint(styleMuted, "  Press [r] to start a release."),
		}
	}
	total := len(m.Run.Steps)
	showHints := innerH >= total*2+1
	now := time.Now()
	var out []string
	out = append(out, "")
	for i, s := range m.Run.Steps {
		var icon, name, dur string
		idxStr := fmt.Sprintf("[%d/%d]", i+1, total)
		durText := "pending"
		if s.Duration > 0 {
			durText = fmtDuration(s.Duration)
		} else if s.Status == "running" && !s.Started.IsZero() {
			durText = fmtDuration(now.Sub(s.Started))
		}
		switch s.Status {
		case "ok":
			icon = m.paint(styleGreen, "+")
			name = m.paint(styleGreen, idxStr+" "+s.Name)
			if durText == "pending" {
				durText = "ok"
			}
			dur = m.paint(styleWhite, durText)
		case "running":
			icon = m.paint(styleYellow, spinnerGlyph(m.AnimFrame))
			name = m.paint(styleCyan, idxStr+" "+s.Name)
			dur = m.paint(styleYellow, durText)
		case "skipped":
			icon = m.paint(styleYellow, "-")
			name = m.paint(styleYellow, idxStr+" "+s.Name)
			dur = m.paint(styleYellow, "skipped")
		case "failed":
			icon = m.paint(styleRed, "x")
			name = m.paint(styleRed, idxStr+" "+s.Name)
			dur = m.paint(styleRed, "failed")
		default:
			icon = m.paint(styleMuted, "-")
			name = m.paint(styleMuted, idxStr+" "+s.Name)
			dur = m.paint(styleMuted, "pending")
		}
		left := " " + icon + " " + name
		gap := innerW - visLen(left) - visLen(dur) - 1
		if gap < 1 {
			gap = 1
		}
		out = append(out, left+strings.Repeat(" ", gap)+dur)

		if showHints {
			hint := s.Hint
			if s.Detail != "" {
				hint = s.Detail
			}
			if hint != "" {
				st := styleMuted
				if s.Status == "failed" {
					st = styleRed
				} else if s.Status == "skipped" {
					st = styleYellow
				}
				out = append(out, "   "+m.paint(st, "("+truncate(hint, innerW-6)+")"))
			}
		}
	}
	return out
}

func (m Model) targetLines() []string {
	if m.Run == nil || len(m.Run.Targets) == 0 {
		return []string{"(none)"}
	}
	out := []string{fmt.Sprintf("%-14s %-5s %s", "TARGET", "STATE", "ARTIFACT")}
	for _, t := range m.Run.Targets {
		out = append(out, fmt.Sprintf("%-14s %-5s %s", truncate(t.Name, 14), t.Status, t.Artifact))
	}
	return out
}

func (m Model) richTargetLines(innerW int) []string {
	if m.Run == nil || len(m.Run.Targets) == 0 {
		return []string{"", m.paint(styleMuted, "  (no targets configured)")}
	}
	showDur := innerW >= 60
	showArt := innerW >= 78
	targetW := 13
	statusW := 9
	barW := 10
	durW := 6
	if innerW < 46 {
		targetW = 12
		statusW = 8
		barW = 8
	}
	if innerW < 42 {
		targetW = 12
		statusW = 7
		barW = 6
	}
	if innerW >= 64 {
		targetW = 14
		statusW = 10
		barW = 14
	}
	if innerW >= 82 {
		barW = 16
	}
	artW := 0
	if showArt {
		artW = innerW - targetW - statusW - (barW + 7) - durW - 7
		if artW < 8 {
			showArt = false
		}
	}

	hdr := "  " +
		m.paint(styleTitle, padRight("TARGET", targetW)) + " " +
		m.paint(styleTitle, padRight("STATUS", statusW)) + " " +
		m.paint(styleTitle, padRight("PROGRESS", barW+7))
	if showDur {
		hdr += " " + m.paint(styleTitle, padRight("DUR", durW))
	}
	if showArt {
		hdr += " " + m.paint(styleTitle, "ARTIFACT")
	}
	sep := " " + m.paint(styleBorder, strings.Repeat("─", innerW-2))
	out := []string{hdr, sep}

	now := time.Now()
	for _, t := range m.Run.Targets {
		var icon, badge string
		pct := t.Progress
		durText := "--"
		if t.Duration > 0 {
			durText = fmtDuration(t.Duration)
		} else if t.Status == "building" && !t.Started.IsZero() {
			durText = fmtDuration(now.Sub(t.Started))
		}
		switch t.Status {
		case "ok":
			icon = m.paint(styleGreen, "+")
			badge = m.paint(styleGreen, padRight("[OK]", statusW))
			pct = 100
		case "building":
			icon = m.paint(styleYellow, spinnerGlyph(m.AnimFrame))
			badge = m.paint(styleCyan, padRight("[BUILD]", statusW))
		case "skipped":
			icon = m.paint(styleYellow, "-")
			badge = m.paint(styleYellow, padRight("[SKIP]", statusW))
			pct = 0
		case "failed":
			icon = m.paint(styleRed, "x")
			badge = m.paint(styleRed, padRight("[FAIL]", statusW))
		default:
			icon = m.paint(styleMuted, "-")
			badge = m.paint(styleMuted, padRight("[QUEUED]", statusW))
			pct = 0
		}
		bar := m.renderBar(pct, barW, t.Status) + " " + m.paint(styleWhite, fmt.Sprintf("%3d%%", pct))
		row := " " + icon + " " +
			m.padVis(m.paint(styleWhite, truncate(t.Name, targetW)), targetW) + " " +
			badge + " " +
			bar
		if showDur {
			row += " " + m.padVis(m.paint(styleMuted, durText), durW)
		}
		if showArt {
			art := t.Artifact
			if t.Status == "queued" {
				art = m.paint(styleMuted, truncate(art, artW))
			} else {
				art = m.paint(styleWhite, truncate(art, artW))
			}
			row += " " + art
		}
		out = append(out, row)
	}
	return out
}

func (m Model) artifactLines() []string {
	if m.Run == nil || len(m.Run.Artifacts) == 0 {
		return []string{"(none)"}
	}
	return m.Run.Artifacts
}

func (m Model) richArtifactLines(innerW int) []string {
	heading := " Assets Manifest & Signatures:"
	if innerW < 31 {
		heading = " Manifest & Signatures:"
	}
	out := []string{m.paint(styleTitle, heading), ""}
	if m.Run == nil || (len(m.Run.ArtifactRows) == 0 && len(m.Run.Artifacts) == 0) {
		return append(out, m.paint(styleMuted, "  (no artifacts yet)"))
	}
	rows := m.Run.ArtifactRows
	if len(rows) == 0 {
		for _, a := range m.Run.Artifacts {
			rows = append(rows, ArtifactRow{Name: a, Status: "ok"})
		}
	}
	for _, a := range rows {
		var icon, name, sub string
		switch a.Status {
		case "ok":
			icon = m.paint(styleGreen, "+")
			name = m.paint(styleWhite, truncate(a.Name, innerW-5))
			if a.Size != "" {
				sub = m.paint(styleMuted, "("+a.Size+")")
			} else if a.Note != "" {
				sub = m.paint(styleMuted, "("+a.Note+")")
			}
		case "building":
			icon = m.paint(styleYellow, spinnerGlyph(m.AnimFrame))
			name = m.paint(styleCyan, truncate(a.Name, innerW-5))
			if a.Note != "" {
				sub = m.paint(styleMuted, "("+a.Note+")")
			}
		case "failed":
			icon = m.paint(styleRed, "x")
			name = m.paint(styleRed, truncate(a.Name, innerW-5))
			sub = m.paint(styleRed, "(failed)")
		default:
			icon = m.paint(styleMuted, "-")
			name = m.paint(styleMuted, truncate(a.Name, innerW-5))
			if a.Note != "" {
				sub = m.paint(styleMuted, "("+a.Note+")")
			}
		}
		out = append(out, " "+icon+" "+name)
		if sub != "" {
			out = append(out, "   "+sub)
		}
	}
	return out
}

func (m Model) contextLines() []string {
	if m.Run != nil && len(m.Run.Context) > 0 {
		return m.Run.Context
	}
	return m.Detail
}

func (m Model) richContextLines(innerW int) []string {
	var out []string
	kv := func(label, val string) {
		if val == "" {
			return
		}
		out = append(out, " "+m.paint(styleMuted, label+": ")+m.paint(styleWhite, truncate(val, innerW-len(label)-4)))
	}
	if m.Run != nil && (m.Run.Branch != "" || m.Run.Adapter != "" || m.Run.SignKey != "" || m.Run.JournalPath != "") {
		if m.Run.Branch != "" {
			kv("Branch", m.Run.Branch)
		}
		if m.Run.Adapter != "" {
			kv("Adapter", m.Run.Adapter)
		}
		if m.Run.Asset != "" {
			kv("Asset", m.Run.Asset)
		}
		if m.Run.Forge != "" {
			kv("Forge", m.Run.Forge)
		}
		if m.Run.Prerelease {
			kv("Channel", "prerelease")
		}
		if m.Run.Retag {
			kv("Retag", "force-move existing tag")
		}
		if m.Run.SignKey != "" {
			kv("Key", m.Run.SignKey)
		}
		if m.Run.JournalPath != "" {
			kv("Journal", m.Run.JournalPath)
		}
	}
	if len(out) == 0 {
		for _, line := range m.contextLines() {
			out = append(out, " "+m.paint(styleWhite, truncate(line, innerW-2)))
		}
	}
	if len(out) == 0 {
		out = append(out, m.paint(styleMuted, " (no context)"))
	}
	return out
}

func (m Model) notesLines() []string {
	if m.Run == nil || len(m.Run.Notes) == 0 {
		return []string{"(no notes)"}
	}
	return m.Run.Notes
}

func (m Model) richNotesLines(innerW int) []string {
	var out []string
	if m.Run != nil && m.Run.Tag != "" {
		hdr := m.paint(styleTitle, m.Run.Tag)
		if m.Run.Bump != "" {
			hdr += " " + m.paint(styleMuted, "("+m.Run.Bump+" release)")
		}
		out = append(out, " "+hdr)
		out = append(out, " "+m.paint(styleBorder, strings.Repeat("─", innerW-2)))
	}
	notes := m.notesLines()
	for _, line := range notes {
		trim := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trim, "## "):
			out = append(out, " "+m.paint(styleCyan, truncate(strings.TrimPrefix(trim, "## "), innerW-2)))
		case strings.HasPrefix(trim, "### "):
			out = append(out, " "+m.paint(styleTitle, truncate(strings.TrimPrefix(trim, "### "), innerW-2)))
		case strings.HasPrefix(trim, "- "):
			out = append(out, " "+m.paint(styleCyan, "*")+" "+m.paint(styleWhite, truncate(strings.TrimPrefix(trim, "- "), innerW-4)))
		default:
			out = append(out, " "+m.paint(styleMuted, truncate(line, innerW-2)))
		}
	}
	return out
}

func joinCols(cols ...[]string) []string {
	maxH := 0
	for _, c := range cols {
		if len(c) > maxH {
			maxH = len(c)
		}
	}
	out := make([]string, maxH)
	for i := 0; i < maxH; i++ {
		var b strings.Builder
		for _, c := range cols {
			if i < len(c) {
				b.WriteString(c[i])
			}
		}
		out[i] = b.String()
	}
	return out
}

func (m Model) viewDashboard(w, h int) string {
	// Full-width 3-column Release Dashboard matching the target design on
	// roomy terminals (>= 100x22).
	if w >= 100 && h >= 22 && m.Form == nil && !m.ShowProjects && !m.ShowThemes {
		return m.viewRichDashboard(w, h)
	}

	// Compact layout (or modal overlay) keeps the projects list visible on the
	// left and matches 80x24 terminals cleanly.
	banner := m.updateBanner(w)
	bodyH := h - 2 - len(banner)
	if bodyH < 3 {
		bodyH = 3
	}
	leftW := w / 5
	if leftW < 20 {
		leftW = 20
	}
	if leftW > 30 {
		leftW = 30
	}
	rightW := w - leftW

	lines := []string{m.header(w)}
	lines = append(lines, banner...)

	switch {
	case m.ShowThemes:
		var tRows []string
		for i, th := range AvailableThemes {
			prefix := "  "
			if i == m.ThemeIdx {
				prefix = "> "
			}
			swatch := ""
			if !m.NoColor {
				swatch = th.Accent.fg() + "■" + th.Secondary.fg() + "■" + th.Green.fg() + "■" + th.Yellow.fg() + "■" + "\x1b[0m" + m.baseSGR() + " "
			}
			label := padRight(th.Name, 22)
			if i == m.ThemeIdx {
				tRows = append(tRows, m.paint(styleSelect, padRight(prefix+label+" ("+th.ID+")", w-4)))
			} else {
				tRows = append(tRows, " "+swatch+m.paint(styleWhite, label)+m.paint(styleMuted, " ("+th.ID+")"))
			}
		}
		lines = append(lines, m.roundBox("SELECT THEME ("+m.theme().Name+")", tRows, w, bodyH, styleActive, styleTitle, true)...)
	case m.ShowProjects:
		pb := m.roundBox("PROJECTS", m.projectLines(w-4), w, bodyH, styleActive, styleTitle, true)
		m.styleRow(pb, 1+m.Selected, styleSelect)
		lines = append(lines, pb...)
	case m.Form != nil:
		var fb []string
		if m.Form.FileBrowser != nil {
			fb = m.roundBox("SELECT NOTES FILE", m.fileBrowserLines(m.Form.FileBrowser, w-2, bodyH-2), w, bodyH, styleActive, styleTitle, true)
		} else {
			fb = m.roundBox(strings.ToUpper(m.Form.Title), m.formLines(w-2), w, bodyH, styleActive, styleTitle, true)
		}
		lines = append(lines, fb...)
	case w < 78 || h < 16:
		left := box("projects", m.projectLines(leftW-4), leftW, bodyH)
		m.styleRow(left, 1+m.Selected, styleSelect)
		detailH := bodyH / 2
		logH := bodyH - detailH
		right := box(m.selectedTitle(), m.Detail, rightW, detailH)
		right = append(right, box("log", m.logTail(logH-2), rightW, logH)...)
		for i := 0; i < bodyH; i++ {
			l := padRight("", leftW)
			if i < len(left) {
				l = left[i]
			}
			if i < len(right) {
				l += right[i]
			}
			lines = append(lines, l)
		}
	default:
		left := box("projects", m.projectLines(leftW-4), leftW, bodyH)
		m.styleRow(left, 1+m.Selected, styleSelect)
		r1 := bodyH / 3
		r2 := bodyH / 3
		r3 := bodyH - r1 - r2
		half := rightW / 2
		logW := rightW * 3 / 5
		type band struct {
			h    int
			a, b []string
		}
		bands := []band{
			{r1, box("pipeline steps", m.stepLines(), half, r1), box("build targets", m.targetLines(), rightW-half, r1)},
			{r2, box("context", m.contextLines(), half, r2), box("artifacts", m.artifactLines(), rightW-half, r2)},
			{r3, box("live logs", m.logTail(r3-2), logW, r3), box("release notes", m.notesLines(), rightW-logW, r3)},
		}
		for i := 0; i < bodyH; i++ {
			l := padRight("", leftW)
			if i < len(left) {
				l = left[i]
			}
			offset := 0
			for _, b := range bands {
				if i < offset+b.h {
					k := i - offset
					if k < len(b.a) {
						l += b.a[k]
					}
					if k < len(b.b) {
						l += b.b[k]
					}
					break
				}
				offset += b.h
			}
			lines = append(lines, l)
		}
	}
	lines = append(lines, m.footer(w))
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

func (m Model) richSidebar(w, h int) []string {
	innerW := w - 2
	innerH := h - 2
	var rows []string

	ps := m.FilteredProjects()
	if len(ps) == 0 {
		rows = append(rows, m.paint(styleMuted, " (no projects)"))
	} else {
		for i, p := range ps {
			mark := " "
			if p.Dirty {
				mark = "!"
			}
			ver := p.Latest
			if len(ver) > 6 {
				ver = truncate(ver, 6)
			}
			nameW := innerW - 12
			if nameW < 4 {
				nameW = 4
			}
			prefix := "  "
			if i == m.Selected {
				prefix = "> "
			}
			plainLine := prefix + padRight(truncate(p.Name, nameW), nameW) + " " + padRight(ver, 6) + " " + mark + " "
			if i == m.Selected {
				rows = append(rows, m.paint(styleSelect, padRight(plainLine, innerW)))
			} else {
				name := m.paint(styleWhite, padRight(truncate(p.Name, nameW), nameW))
				vstr := m.paint(styleMuted, padRight(ver, 6))
				mstr := m.paint(styleYellow, mark)
				rows = append(rows, "  "+name+" "+vstr+" "+mstr)
			}
		}
	}

	// Reserve the bottom of the sidebar for the ship mark when it fits, then
	// the navigation hint. The mark stays out of the project list's way.
	logoH := len(shipLogoASCII)
	showLogo := len(rows)+logoH+1 <= innerH
	if showLogo {
		for len(rows) < innerH-logoH-1 {
			rows = append(rows, "")
		}
		for _, line := range shipLogoASCII {
			rows = append(rows, m.paint(styleActive, line))
		}
	} else {
		for len(rows) < innerH-1 {
			rows = append(rows, "")
		}
	}
	if len(rows) < innerH {
		hint := " j/k:move /:filter"
		if innerW < 19 {
			hint = " j/k move / filter"
		}
		rows = append(rows, m.paint(styleMuted, hint))
	}

	return m.roundBox("PROJECTS", rows, w, h, styleBorder, styleTitle, true)
}

func (m Model) viewRichDashboard(w, h int) string {
	hdr := m.dashboardHeader(w) // 3 rows
	banner := m.updateBanner(w)
	ftr := m.dashboardFooter(w) // 3 rows
	bodyH := h - len(hdr) - len(ftr) - len(banner)
	if bodyH < 12 {
		bodyH = 12
	}

	// Visible PROJECTS sidebar on the left so switching is always obvious.
	sideW := 0
	if w >= 120 {
		sideW = 22
	} else if w >= 100 {
		sideW = 20
	}
	mainW := w - sideW

	topH := (bodyH * 64) / 100
	if topH < 9 {
		topH = 9
	}
	botH := bodyH - topH
	if botH < 5 {
		botH = 5
		topH = bodyH - botH
	}

	// 3 columns for the release dashboard right of the sidebar.
	leftW := (mainW * 27) / 100
	if leftW < 27 {
		leftW = 27
	}
	rightW := (mainW * 26) / 100
	if rightW < 23 {
		rightW = 23
	}
	midW := mainW - leftW - rightW

	stepsBorder := styleBorder
	if m.Job != nil && m.Job.Running {
		stepsBorder = styleActive
	}
	targetsBorder := styleBorder
	if m.Run != nil {
		for _, t := range m.Run.Targets {
			if t.Status == "building" {
				targetsBorder = styleActive
				break
			}
		}
	}

	artTitle := "CLIENT CONTRACT & ARTIFACTS"
	if rightW < 33 {
		artTitle = "ARTIFACTS & SIGNATURES"
	}
	if rightW < 26 {
		artTitle = "ARTIFACTS"
	}
	stepsTitle := fmt.Sprintf("PIPELINE STEPS [%s]", runProgress(m.Run))
	if leftW < 26 {
		stepsTitle = fmt.Sprintf("STEPS [%s]", runProgress(m.Run))
	}
	pSteps := m.roundBox(stepsTitle, m.richStepLines(leftW-2, topH-2), leftW, topH, stepsBorder, styleTitle, true)
	pTargets := m.roundBox("BUILD TARGETS MATRIX", m.richTargetLines(midW-2), midW, topH, targetsBorder, styleTitle, true)
	pArtifacts := m.roundBox(artTitle, m.richArtifactLines(rightW-2), rightW, topH, styleBorder, styleTitle, true)

	pContext := m.roundBox("CONTEXT INFO", m.richContextLines(leftW-2), leftW, botH, styleBorder, styleTitle, true)
	pLogs := m.roundBox("LIVE STEP LOGS", m.styledLogTail(botH-2, midW-2), midW, botH, styleBorder, styleTitle, true)
	pNotes := m.roundBox("RELEASE NOTES PREVIEW", m.richNotesLines(rightW-2), rightW, botH, styleBorder, styleTitle, true)

	mainRows := append(joinCols(pSteps, pTargets, pArtifacts), joinCols(pContext, pLogs, pNotes)...)

	var out []string
	out = append(out, hdr...)
	out = append(out, banner...)
	if sideW > 0 {
		pSide := m.richSidebar(sideW, bodyH)
		out = append(out, joinCols(pSide, mainRows)...)
	} else {
		out = append(out, mainRows...)
	}
	out = append(out, ftr...)
	if len(out) > h {
		out = out[:h]
	}
	return strings.Join(out, "\n")
}

func settingsCategorySubtitle(name string) string {
	switch name {
	case "General":
		return "Default build matrix and concurrency settings for all projects"
	case "Update":
		return "Update checks and channel for ship itself; installs always stay explicit"
	case "Signing":
		return "Minisign secret and public keys used for artifact verification"
	case "Project":
		return "Overrides stored in this repository's ship.toml"
	case "Packaging":
		return "Installable package formats (deb, rpm, xbps) and metadata in [package]"
	case "Projects":
		return "Add, scan, initialize, and refresh repositories in your fleet"
	case "Release":
		return "Trigger releases, verify signatures, bump versions, view history"
	case "Doctor":
		return "Check local toolchains, signing keys, and GitHub authentication"
	case "Shortcuts":
		return "Keyboard shortcuts across the dashboard and preferences"
	default:
		return ""
	}
}

func (m Model) viewOnboard(w, h int) string {
	bodyH := h - 2
	if bodyH < 8 {
		bodyH = 8
	}
	keyPath := m.Onboard.KeyPath
	if keyPath == "" {
		keyPath = "~/.config/ship/minisign.key"
	}
	pubPath := m.Onboard.PublicKeyPath
	if pubPath == "" {
		pubPath = "~/.config/ship/minisign.pub"
	}
	cfgPath := m.Onboard.ConfigPath
	if cfgPath == "" {
		cfgPath = "~/.config/ship/config.toml"
	}
	rows := []string{
		"",
		m.paint(styleTitle, "  Welcome to ship"),
		"",
		m.paint(styleWhite, "  This machine has no ship signing key configured yet."),
		m.paint(styleMuted, "  Onboarding creates one passwordless Ed25519 minisign key pair and writes the global config."),
		"",
		m.paint(styleCyan, "  Config:     ") + m.paint(styleWhite, cfgPath),
		m.paint(styleCyan, "  Private key:") + m.paint(styleWhite, keyPath),
		m.paint(styleCyan, "  Public key: ") + m.paint(styleWhite, pubPath),
		"",
	}
	if m.Onboard.Detail != "" {
		rows = append(rows, m.paint(styleYellow, "  "+truncate(m.Onboard.Detail, w-6)))
		rows = append(rows, "")
	}
	if m.OnboardErr != "" {
		rows = append(rows, m.paint(styleRed, "  Onboarding failed: "+truncate(firstLine(m.OnboardErr), w-24)))
		rows = append(rows, m.paint(styleMuted, "  Fix the issue above, then press Enter to retry, or q to quit."))
		rows = append(rows, "")
	}
	if m.OnboardBusy {
		rows = append(rows, m.paint(styleYellow, "  Creating key pair with minisign..."))
	} else {
		rows = append(rows, m.paint(styleGreen, "  Press Enter to create the key pair."))
		rows = append(rows, m.paint(styleMuted, "  Once created, onboarding is a no-op in both the TUI and the CLI."))
	}
	lines := []string{m.header(w)}
	lines = append(lines, m.roundBox("FIRST-RUN ONBOARDING", rows, w, bodyH, styleActive, styleTitle, true)...)
	lines = append(lines, m.footer(w))
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewSettings(w, h int) string {
	hdr := m.header(w)
	banner := m.updateBanner(w)
	ftr := m.footer(w)
	bodyH := h - 2 - len(banner)
	if bodyH < 6 {
		bodyH = 6
	}
	if m.Settings == nil {
		b := m.roundBox("PREFERENCES", []string{m.paint(styleMuted, " loading settings...")}, w, bodyH, styleBorder, styleTitle, true)
		lines := append([]string{hdr}, banner...)
		lines = append(lines, b...)
		lines = append(lines, ftr)
		return strings.Join(lines[:h], "\n")
	}

	s := m.Settings
	sideW := 22
	if w < 70 {
		sideW = 16
	}
	mainW := w - sideW

	leftBorder := styleBorder
	rightBorder := styleBorder
	if s.FocusRight {
		rightBorder = styleActive
	} else {
		leftBorder = styleActive
	}

	// Left pane: categories sidebar
	sideInner := sideW - 2
	var sideRows []string
	sideRows = append(sideRows, " "+m.paint(styleMuted, "<- Back (Esc)"))
	sideRows = append(sideRows, " "+m.paint(styleBorder, strings.Repeat("─", sideInner-2)))
	sideRows = append(sideRows, "")
	for i, cat := range settingsCategories {
		if i == s.Category {
			lbl := "> " + cat
			if s.FocusRight {
				sideRows = append(sideRows, m.paint(styleCyan, padRight(" "+lbl, sideInner)))
			} else {
				sideRows = append(sideRows, m.paint(styleSelect, padRight(" "+lbl, sideInner)))
			}
		} else {
			sideRows = append(sideRows, "   "+m.paint(styleWhite, truncate(cat, sideInner-4)))
		}
	}
	for len(sideRows) < bodyH-3 {
		sideRows = append(sideRows, "")
	}
	if len(sideRows) < bodyH-2 {
		sideRows = append(sideRows, m.paint(styleMuted, truncate(" Tab/h/l: pane", sideInner)))
	}
	pLeft := m.roundBox("PREFERENCES", sideRows, sideW, bodyH, leftBorder, styleTitle, true)

	// Right pane: category header + description cards with right-aligned controls
	mainInner := mainW - 2
	catName := s.CategoryName()
	var mainRows []string

	titleLine := " " + m.paint(styleTitle, catName)
	if s.Dirty {
		badge := m.paint(styleYellow, "* UNSAVED (w to save)")
		gap := mainInner - visLen(titleLine) - visLen(badge) - 1
		if gap < 1 {
			gap = 1
		}
		titleLine += strings.Repeat(" ", gap) + badge
	}
	mainRows = append(mainRows, titleLine)
	mainRows = append(mainRows, " "+m.paint(styleMuted, truncate(settingsCategorySubtitle(catName), mainInner-2)))
	mainRows = append(mainRows, " "+m.paint(styleBorder, strings.Repeat("─", mainInner-2)))
	mainRows = append(mainRows, "")

	if catName == "Shortcuts" {
		shortcuts := [][2]string{
			{"h / l / Tab", "switch between categories and settings"},
			{"j / k / arrows", "move selection"},
			{"Enter / Space", "edit field, cycle option, or run action"},
			{"w", "save global & project config changes"},
			{"Esc", "cancel edit, return to sidebar, or exit"},
			{"r", "release form (from dashboard)"},
			{"a", "edit release packages / notes (from dashboard)"},
			{"v", "verify latest release (from dashboard)"},
			{"H", "release history (from dashboard)"},
			{"d", "doctor checks (from dashboard)"},
		}
		for _, sc := range shortcuts {
			mainRows = append(mainRows, "  "+m.paint(styleCyan, padRight(sc[0], 18))+"  "+m.paint(styleWhite, truncate(sc[1], mainInner-24)))
		}
	} else {
		fields := s.CategoryFields()
		if len(fields) == 0 {
			mainRows = append(mainRows, "  "+m.paint(styleMuted, "No project config loaded. Select a repo on the dashboard first."))
		}
		ctrlW := 28
		if mainInner < 64 {
			ctrlW = 20
		}
		textW := mainInner - ctrlW - 4
		if textW < 18 {
			textW = 18
		}
		for i, f := range fields {
			isSel := s.FocusRight && i == s.Selected
			var ctrl string
			switch f.Kind {
			case "action":
				btn := "[ " + f.Value + " -> ]"
				if isSel {
					ctrl = m.paint(styleSelect, btn)
				} else {
					ctrl = m.paint(styleCyan, btn)
				}
			case "choice":
				v := f.Value
				if v == "" {
					v = "(default)"
				}
				btn := "[ " + truncate(v, ctrlW-6) + " v ]"
				if isSel {
					ctrl = m.paint(styleSelect, btn)
				} else {
					ctrl = m.paint(styleWhite, btn)
				}
			case "toggle":
				if f.Bool {
					ctrl = m.paint(styleGreen, "[ ON ]")
				} else {
					ctrl = m.paint(styleMuted, "[ OFF ]")
				}
			case "multiselect":
				v := f.Value
				if v == "" {
					v = "(default)"
				}
				btn := "[ " + truncate(v, ctrlW-6) + " v ]"
				if isSel {
					ctrl = m.paint(styleSelect, btn)
				} else {
					ctrl = m.paint(styleCyan, btn)
				}
			case "select":
				v := f.Value
				if v == "" && s.DetectedLicense != "" {
					v = "auto: " + s.DetectedLicense
				} else if v == "" {
					v = "(choose)"
				}
				btn := "[ " + truncate(v, ctrlW-6) + " v ]"
				if isSel {
					ctrl = m.paint(styleSelect, btn)
				} else if f.Value == "" && s.DetectedLicense != "" {
					ctrl = m.paint(styleGreen, btn)
				} else if f.Value == "" {
					ctrl = m.paint(styleMuted, btn)
				} else {
					ctrl = m.paint(styleCyan, btn)
				}
			default: // text
				v := f.Value
				if isSel && s.Editing {
					v = s.EditBuf + "_"
				} else if v == "" {
					v = "(empty)"
				}
				btn := "[ " + truncate(v, ctrlW-4) + " ]"
				if isSel && s.Editing {
					ctrl = m.paint(styleActive, btn)
				} else if isSel {
					ctrl = m.paint(styleSelect, btn)
				} else if f.Value == "" {
					ctrl = m.paint(styleMuted, btn)
				} else {
					ctrl = m.paint(styleWhite, btn)
				}
			}

			leftPrefix := "  "
			titleSt := styleWhite
			if isSel {
				leftPrefix = m.paint(styleCyan, "> ")
				titleSt = styleTitle
			}
			tCell := m.padVis(leftPrefix+m.paint(titleSt, truncate(f.Label, textW-2)), textW)
			cGap := mainInner - visLen(tCell) - visLen(ctrl) - 2
			if cGap < 1 {
				cGap = 1
			}
			mainRows = append(mainRows, tCell+strings.Repeat(" ", cGap)+ctrl)

			if f.Desc != "" {
				mainRows = append(mainRows, "  "+m.paint(styleMuted, truncate(f.Desc, mainInner-4)))
			}
			if i < len(fields)-1 {
				mainRows = append(mainRows, " "+m.paint(styleBorder, strings.Repeat("─", mainInner-2)))
			}
		}

		// Inline dropdown picker below the fields when selecting formats or license.
		if s.Picker != nil {
			pk := s.Picker
			var pRows []string
			for pi, opt := range pk.Options {
				marker := "  "
				if pi == pk.Cursor {
					marker = "> "
				}
				box := ""
				if pk.Multi {
					if opt.Selected {
						box = "[x] "
					} else {
						box = "[ ] "
					}
				} else {
					if opt.Selected {
						box = "(*) "
					} else {
						box = "( ) "
					}
				}
				line := " " + marker + box + padRight(opt.Value, 14) + " " + opt.Hint
				if pi == pk.Cursor {
					pRows = append(pRows, m.paint(styleSelect, padRight(line, mainInner-4)))
				} else {
					st := styleWhite
					if opt.Selected {
						st = styleCyan
					}
					pRows = append(pRows, m.paint(st, truncate(line, mainInner-4)))
				}
			}
			mainRows = append(mainRows, "")
			boxH := len(pRows) + 2
			pw := mainInner - 2
			if pw > 62 {
				pw = 62
			}
			for _, pl := range m.roundBox(pk.Title, pRows, pw, boxH, styleActive, styleTitle, false) {
				mainRows = append(mainRows, " "+pl)
			}
		}

		// Dedicated inline edit bar at the bottom when typing a text field so
		// it is NEVER ambiguous or "frozen".
		if s.Editing && s.Selected >= 0 && s.Selected < len(fields) {
			mainRows = append(mainRows, "")
			editLabel := " EDIT " + fields[s.Selected].Label + ": "
			editLine := m.paint(styleActive, editLabel) + m.paint(styleTitle, s.EditBuf+"_")
			mainRows = append(mainRows, m.paint(styleBorder, " "+strings.Repeat("─", mainInner-2)))
			mainRows = append(mainRows, editLine)
			mainRows = append(mainRows, m.paint(styleMuted, "  Press Enter to apply, Esc to cancel"))
		}
	}

	rightTitle := strings.ToUpper(catName)
	pRight := m.roundBox(rightTitle, mainRows, mainW, bodyH, rightBorder, styleTitle, true)

	lines := []string{hdr}
	lines = append(lines, banner...)
	lines = append(lines, joinCols(pLeft, pRight)...)
	lines = append(lines, ftr)
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewHistory(w, h int) string {
	lines := []string{m.header(w)}
	bodyH := h - 2
	var rows []string
	if len(m.History) == 0 {
		rows = append(rows, "", m.paint(styleMuted, "  (no release history yet)"))
	} else {
		rows = append(rows, "  "+m.paint(styleTitle, padRight("WHEN", 22))+" "+m.paint(styleTitle, padRight("PROJECT", 20))+" "+m.paint(styleTitle, "TAG"))
		rows = append(rows, " "+m.paint(styleBorder, strings.Repeat("─", w-4)))
		for _, e := range m.History {
			rows = append(rows, "  "+m.paint(styleMuted, padRight(e.At, 22))+" "+m.paint(styleWhite, padRight(e.Project, 20))+" "+m.paint(styleCyan, e.Tag))
		}
	}
	lines = append(lines, m.roundBox("RELEASE HISTORY (ship log)", rows, w, bodyH, styleBorder, styleTitle, true)...)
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
		st := styleGreen
		icon := "+"
		switch strings.ToLower(c.Status) {
		case "warn", "warning":
			st = styleYellow
			icon = "!"
		case "fail", "error", "missing":
			st = styleRed
			icon = "x"
		}
		rows = append(rows, " "+m.paint(st, icon+" "+padRight(c.Status, 7))+" "+m.paint(styleWhite, padRight(c.Check, 28))+" "+m.paint(styleMuted, c.Detail))
	}
	if len(rows) == 0 {
		rows = append(rows, m.paint(styleMuted, " checking..."))
	}
	lines = append(lines, m.roundBox("DOCTOR CHECKS", rows, w, bodyH, styleBorder, styleTitle, true)...)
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
		{"p / Tab", "open project switcher"},
		{"t", "theme picker (16 themes, live preview)"},
		{"/", "filter projects"},
		{"r", "release options (bump, tag, prerelease/stable, retag, targets, draft, dry-run, ...)"},
		{"a", "edit packages or notes on an existing release (ship attach)"},
		{"V", "set the version of the selected project"},
		{"v", "verify its latest release"},
		{"s", "settings & CLI ops (config, add, scan, init, history)"},
		{"H", "release history (ship log)"},
		{"d", "doctor: environment checks"},
		{"l", "full-screen log"},
		{"x", "abort running job"},
		{"?", "this help"},
		{"esc", "close modal or screen"},
		{"q / Ctrl-C", "quit"},
	}
	lines := []string{m.paint(styleHeader, padRight(" help", w)), ""}
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf("  %s%s", m.paint(styleCyan, padRight(r[0], 16)), r[1]))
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
		lines = append(lines, padRight(truncate(l, w), w))
	}
	for len(lines) < h-1 {
		lines = append(lines, strings.Repeat(" ", w))
	}
	lines = append(lines, m.padVis(m.footer(w), w))
	return strings.Join(lines[:h], "\n")
}
