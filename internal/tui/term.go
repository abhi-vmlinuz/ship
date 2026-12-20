package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/detect"
	"github.com/abhi-vmlinuz/ship/internal/doctor"
	"github.com/abhi-vmlinuz/ship/internal/notes"
	"github.com/abhi-vmlinuz/ship/internal/release"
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

// frame wraps a rendered view in cursor control. Raw mode disables the
// kernel's newline translation, so every line break must be an explicit CRLF.
func frame(m Model) string {
	body := strings.ReplaceAll(m.View(), "\n", "\r\n")
	if m.NoColor {
		return homeCursor + body + clearBelow
	}
	return homeCursor + sgrBase + body + clearBelow + "\x1b[0m"
}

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

	winch := make(chan os.Signal, 1)
	signal.Notify(winch, syscall.SIGWINCH)
	defer signal.Stop(winch)

	var cancel context.CancelFunc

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
	execEffects(m, effects, events, &cancel)
	render()

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case msg := <-keys:
			m, effects = m.Update(msg)
			execEffects(m, effects, events, &cancel)
			if m.Quit {
				return 0
			}
			render()
		case msg := <-events:
			m, effects = m.Update(msg)
			execEffects(m, effects, events, &cancel)
			render()
		case <-ticker.C:
			m, effects = m.Update(TickMsg(time.Now()))
			execEffects(m, effects, events, &cancel)
			render()
		case <-winch:
			render()
		}
	}
}

// execEffects performs the side effects Update asked for.
func execEffects(m Model, effects []Effect, events chan<- Msg, cancel *context.CancelFunc) {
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
		case RefreshDoctor:
			go func() { events <- DoctorMsg{Checks: doctor.Checks()} }()
		case OpenSettings:
			go func(path string) {
				g, err := config.LoadGlobal()
				var p *config.Project
				if path != "" {
					proj, perr := config.LoadProject(path)
					if perr != nil {
						err = perr
					} else {
						p = &proj
					}
				}
				events <- SettingsMsg{Global: g, Project: p, Path: path, Err: err}
			}(e.Path)
		case SaveSettings:
			go func(e SaveSettings) {
				if err := config.SaveGlobal(e.Global); err != nil {
					events <- JobEventMsg{Kind: "log", Line: "save failed: " + err.Error()}
					return
				}
				if e.Project != nil && e.Path != "" {
					if err := config.SaveProject(e.Path, *e.Project); err != nil {
						events <- JobEventMsg{Kind: "log", Line: "save failed: " + err.Error()}
						return
					}
				}
				events <- JobEventMsg{Kind: "log", Line: "settings saved"}
			}(e)
		case StartJob:
			go func(spec JobSpec) {
				ctx, c := context.WithCancel(context.Background())
				*cancel = c
				if spec.Kind == "release" {
					if lines, err := previewNotes(spec.Path); err == nil {
						events <- NotesMsg{Lines: lines}
					}
				}
				RunJob(ctx, spec, events)
			}(e.Spec)
		case Abort:
			if *cancel != nil {
				(*cancel)()
			}
		}
	}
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
