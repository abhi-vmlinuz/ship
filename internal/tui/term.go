package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

// Options configure an interactive run.
type Options struct {
	Version string
	In      *os.File
	Out     io.Writer
}

const (
	enterAltScreen = "\x1b[?1049h\x1b[?25l"
	exitAltScreen  = "\x1b[?25h\x1b[?1049l"
	homeCursor     = "\x1b[H"
	clearBelow     = "\x1b[J"
)

// Run starts the interactive UI and blocks until it exits.
// It is the only impure part of the package.
func Run(opts Options) int {
	in, out := opts.In, opts.Out
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	fd := int(in.Fd())
	if !term.IsTerminal(fd) {
		fmt.Fprintln(out, "ship: the TUI needs a terminal (use the CLI commands instead)")
		return 1
	}
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		fmt.Fprintf(out, "ship: %v\n", err)
		return 1
	}
	defer term.Restore(fd, oldState)
	fmt.Fprint(out, enterAltScreen)
	defer fmt.Fprint(out, exitAltScreen)

	keys := make(chan Msg, 64)
	events := make(chan Msg, 512)
	go readKeys(in, keys)

	m := New()
	m.Version = opts.Version
	m.NoColor = os.Getenv("NO_COLOR") != ""
	m, effects := m.Update(TickMsg(time.Now()))

	render := func() {
		if w, h, err := term.GetSize(fd); err == nil {
			m.Width, m.Height = w, h
		}
		fmt.Fprint(out, frame(m))
	}
	execEffects(m, effects, events)
	render()

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		var msg Msg
		select {
		case msg = <-keys:
		case msg = <-events:
		case <-ticker.C:
			msg = TickMsg(time.Now())
		}
		m, effects = m.Update(msg)
		execEffects(m, effects, events)
		if m.Quit {
			return 0
		}
		render()
	}
}

// frame wraps a rendered view in cursor control. Raw mode disables the
// kernel's newline translation, so every line break must be an explicit CRLF.
func frame(m Model) string {
	body := strings.ReplaceAll(m.View(), "\n", "\r\n")
	if m.NoColor {
		return homeCursor + body + clearBelow
	}
	return homeCursor + sgrBase + body + clearBelow + "\x1b[0m"
}

// execEffects performs the side effects Update asked for.
func execEffects(m Model, effects []Effect, events chan<- Msg) {
	for _, e := range effects {
		switch e := e.(type) {
		case Refresh:
			// Collect first, then resolve the selection against the fresh list,
			// so the detail pane matches the project it names.
			go func(prev Model) {
				projects := CollectProjects()
				prev.Projects = projects
				var detail []string
				if row, ok := prev.SelectedProject(); ok {
					detail = CollectDetail(row)
				}
				events <- RefreshMsg{Projects: projects, Detail: detail}
			}(m)
		case StartJob:
			go RunJob(context.Background(), e.Spec, events)
		}
	}
}

// readKeys decodes raw terminal input into messages.
func readKeys(in *os.File, keys chan<- Msg) {
	buf := make([]byte, 64)
	for {
		n, err := in.Read(buf)
		if err != nil {
			return
		}
		for _, k := range decodeKeys(buf[:n]) {
			keys <- k
		}
	}
}

// decodeKeys maps raw bytes to key messages. Arrows are recognized when the
// whole escape sequence arrives in one read, which terminals do in practice.
func decodeKeys(b []byte) []KeyMsg {
	var out []KeyMsg
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == 3:
			out = append(out, KeyMsg{Type: KeyCtrlC})
		case c == 13 || c == 10:
			out = append(out, KeyMsg{Type: KeyEnter})
		case c == 127 || c == 8:
			out = append(out, KeyMsg{Type: KeyBackspace})
		case c == 9:
			out = append(out, KeyMsg{Type: KeyTab})
		case c == 27:
			if i+2 < len(b) && b[i+1] == '[' {
				switch b[i+2] {
				case 'A':
					out = append(out, KeyMsg{Type: KeyUp})
				case 'B':
					out = append(out, KeyMsg{Type: KeyDown})
				}
				i += 2
			} else {
				out = append(out, KeyMsg{Type: KeyEsc})
			}
		case c >= 32:
			out = append(out, KeyMsg{Type: KeyRune, Rune: rune(c)})
		}
	}
	return out
}
