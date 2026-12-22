package tui

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/doctor"
	"github.com/abhi-vmlinuz/ship/internal/history"
	"github.com/abhi-vmlinuz/ship/internal/onboard"
	"github.com/abhi-vmlinuz/ship/internal/project"
	upd "github.com/abhi-vmlinuz/ship/internal/update"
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
	clearScreen    = "\x1b[2J"
	clearEOL       = "\x1b[K"
	clearBelow     = "\x1b[J"
)

// frame wraps a rendered view in cursor control. Raw mode disables the
// kernel's newline translation, so every line break must be an explicit CRLF.
// Appending clearEOL to every line prevents stale characters from shorter lines
// bleeding through from previous screens (e.g. dashboard -> log/settings).
func frame(m Model) string {
	lines := strings.Split(m.View(), "\n")
	for i, l := range lines {
		lines[i] = l + clearEOL
	}
	body := strings.Join(lines, "\r\n")
	base := m.baseSGR()
	if m.NoColor {
		return homeCursor + body + clearBelow
	}
	return homeCursor + base + body + clearBelow + "\x1b[0m"
}

// cachedUpdateFor loads the last update check when it belongs to this binary
// version, so a known update is visible immediately without a network call.
func cachedUpdateFor(current string) upd.CheckResult {
	res, err := upd.LoadResult()
	if err != nil || !res.Available {
		return upd.CheckResult{}
	}
	if strings.TrimPrefix(res.Current, "v") != strings.TrimPrefix(current, "v") {
		return upd.CheckResult{}
	}
	return res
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
	m.ThemeIdx = loadSavedTheme()
	m.UpdateInfo = cachedUpdateFor(m.Version)
	if st, err := onboard.Inspect(); err == nil && !st.Done {
		m.Screen = ScreenOnboard
		m.Onboard = st
	}
	m, effects := m.Update(TickMsg(time.Now()))

	prevScreen := m.Screen
	prevModal := m.Form != nil || m.ShowProjects || m.ShowThemes
	render := func() {
		if w, h, err := term.GetSize(fd); err == nil {
			m.Width, m.Height = w, h
		}
		curModal := m.Form != nil || m.ShowProjects || m.ShowThemes
		if m.Screen != prevScreen || curModal != prevModal {
			fmt.Fprint(out, clearScreen)
			prevScreen = m.Screen
			prevModal = curModal
		}
		fmt.Fprint(out, frame(m))
	}
	execEffects(m, effects, events, &cancel)
	render()

	updateRunning := false
	autoCheck := func(m Model) {
		if updateRunning || (m.Job != nil && m.Job.Running) {
			return
		}
		g, err := config.LoadGlobal()
		if err != nil || !upd.ShouldCheck(g, m.Version, time.Now()) {
			return
		}
		updateRunning = true
		go func() {
			client := upd.ShipClient(g, m.Version)
			res, err := client.RunCheck(context.Background())
			events <- UpdateCheckMsg{Result: res, Err: err}
		}()
	}
	autoCheck(m)

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	animTicker := time.NewTicker(200 * time.Millisecond)
	defer animTicker.Stop()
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
			if _, ok := msg.(UpdateCheckMsg); ok {
				updateRunning = false
			}
			m, effects = m.Update(msg)
			execEffects(m, effects, events, &cancel)
			render()
		case now := <-animTicker.C:
			if m.Job != nil && m.Job.Running {
				m, effects = m.Update(AnimTickMsg(now))
				execEffects(m, effects, events, &cancel)
				render()
			}
		case <-ticker.C:
			m, effects = m.Update(TickMsg(time.Now()))
			execEffects(m, effects, events, &cancel)
			autoCheck(m)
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
				var run *RunView
				if row, ok := prev.SelectedProject(); ok {
					detail = CollectDetail(row)
					run = CollectRelease(row)
				}
				events <- RefreshMsg{Projects: projects, Detail: detail, Run: run}
			}(m)
		case RefreshDoctor:
			go func() { events <- DoctorMsg{Checks: doctor.Checks()} }()
		case OpenSettings:
			go func(path string) {
				g, err := config.LoadGlobal()
				var p *config.Project
				detected := ""
				if path != "" {
					proj, perr := config.LoadProject(path)
					if perr != nil {
						err = perr
					} else {
						p = &proj
					}
					detected = detectRepoLicense(path)
				}
				info, _ := upd.LoadResult()
				onboardState, _ := onboard.Inspect()
				events <- SettingsMsg{Global: g, Project: p, Path: path, DetectedLicense: detected, UpdateInfo: info, Onboard: onboardState, Err: err}
			}(e.Path)
		case SaveSettings:
			go func(e SaveSettings) {
				if err := config.SaveGlobal(e.Global); err != nil {
					events <- StatusMsg{Text: "save failed: " + err.Error(), Err: true}
					return
				}
				if e.Project != nil && e.Path != "" {
					if err := config.SaveProject(e.Path, *e.Project); err != nil {
						events <- StatusMsg{Text: "save failed: " + err.Error(), Err: true}
						return
					}
				}
				events <- StatusMsg{Text: "settings saved", Refresh: true}
			}(e)
		case OpenHistory:
			go func() {
				entries, err := history.Read(filepath.Join(config.StateDir(), "history.jsonl"), 50)
				events <- HistoryMsg{Entries: entries, Err: err}
			}()
		case AddProject:
			go func(path, name, forge string) {
				abs, err := filepath.Abs(path)
				if err != nil {
					events <- StatusMsg{Text: "add failed: " + err.Error(), Err: true}
					return
				}
				p, _, err := project.Add(abs, name, forge)
				if err != nil {
					events <- StatusMsg{Text: "add failed: " + err.Error(), Err: true}
					return
				}
				events <- StatusMsg{Text: fmt.Sprintf("added %s (%s)", p.Name, p.Build.Adapter), Refresh: true}
			}(e.Path, e.Name, e.Forge)
		case ScanDir:
			go func(root string) {
				absRoot, err := filepath.Abs(root)
				if err != nil {
					events <- StatusMsg{Text: "scan failed: " + err.Error(), Err: true}
					return
				}
				added := 0
				skipped := 0
				_ = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, err error) error {
					if err != nil {
						return nil
					}
					if d.IsDir() && d.Name() == ".git" {
						repo := filepath.Dir(path)
						if _, _, aerr := project.Add(repo, "", ""); aerr != nil {
							skipped++
						} else {
							added++
						}
						return filepath.SkipDir
					}
					return nil
				})
				events <- StatusMsg{Text: fmt.Sprintf("scan complete: added %d, skipped %d", added, skipped), Refresh: true}
			}(e.Root)
		case InitProject:
			go func(dir, lang, formats string) {
				if dir == "" {
					dir, _ = os.Getwd()
				}
				_, _, err := project.Init(project.InitOptions{Dir: dir, Lang: lang, Formats: splitList(formats)})
				if err != nil {
					events <- StatusMsg{Text: "init failed: " + err.Error(), Err: true}
					return
				}
				events <- StatusMsg{Text: "wrote " + filepath.Join(dir, "ship.toml"), Refresh: true}
			}(e.Path, e.Lang, e.Formats)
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
		case RunOnboard:
			go func() {
				res, err := onboard.Run(context.Background())
				events <- OnboardMsg{Result: res, Err: err}
			}()
		case InstallUpdate:
			go func(version string) {
				g, err := config.LoadGlobal()
				if err != nil {
					events <- UpdateInstallMsg{Action: "install", Err: err}
					return
				}
				res, err := upd.ShipClient(g, version).Install(context.Background())
				events <- UpdateInstallMsg{Action: "install", Result: res, Err: err}
			}(m.Version)
		case RollbackUpdate:
			go func(version string) {
				g, err := config.LoadGlobal()
				if err != nil {
					events <- UpdateInstallMsg{Action: "rollback", Err: err}
					return
				}
				res, err := upd.ShipClient(g, version).Rollback(context.Background())
				events <- UpdateInstallMsg{Action: "rollback", Result: res, Err: err}
			}(m.Version)
		case CheckUpdate:
			go func(version string) {
				g, err := config.LoadGlobal()
				if err != nil {
					events <- UpdateCheckMsg{Err: err}
					return
				}
				client := upd.ShipClient(g, version)
				res, err := client.RunCheck(context.Background())
				events <- UpdateCheckMsg{Result: res, Err: err}
			}(m.Version)
		case Abort:
			if *cancel != nil {
				(*cancel)()
			}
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
				case 'C':
					out = append(out, KeyMsg{Type: KeyRight})
				case 'D':
					out = append(out, KeyMsg{Type: KeyLeft})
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
