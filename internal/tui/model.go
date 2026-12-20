package tui

import (
	"strings"
	"time"
)

type Screen int

const (
	ScreenDashboard Screen = iota
	ScreenLog
	ScreenHelp
)

type KeyType int

const (
	KeyRune KeyType = iota
	KeyUp
	KeyDown
	KeyEnter
	KeyEsc
	KeyBackspace
	KeyCtrlC
	KeyTab
)

// KeyMsg is one decoded key press.
type KeyMsg struct {
	Type KeyType
	Rune rune
}

// TickMsg fires on the refresh timer.
type TickMsg time.Time

// RefreshMsg carries freshly collected project rows and detail.
type RefreshMsg struct {
	Projects []ProjectRow
	Detail   []string
	Err      error
}

// JobEventMsg streams progress from a running job.
type JobEventMsg struct {
	Kind string // "log", "step", "done"
	Line string
	Err  error
}

// Msg is anything Update accepts.
type Msg interface{}

// ProjectRow is one project in the list.
type ProjectRow struct {
	Name    string
	Path    string
	Forge   string
	Latest  string
	NextTag string
	Targets []string
	Dirty   bool
	Journal string
	Err     string
}

// Confirm is a modal awaiting y/n.
type Confirm struct {
	Title string
	Lines []string
	Spec  JobSpec
}

// Job is the running (or last finished) background job.
type Job struct {
	Kind    string
	Project string
	Step    string
	Running bool
	Started time.Time
	Err     error
}

// Effect is work the runtime must perform after Update.
type Effect interface{}

// Refresh re-collects project state.
type Refresh struct{}

// StartJob launches a background job.
type StartJob struct {
	Spec JobSpec
}

// JobSpec describes a job to run.
type JobSpec struct {
	Kind    string // "release" or "verify"
	Project string
	Path    string
	Tag     string
}

// Model is the whole UI state. Update is pure.
type Model struct {
	Version   string
	Width     int
	Height    int
	NoColor   bool
	Projects  []ProjectRow
	Selected  int
	Filter    string
	Filtering bool
	Screen    Screen
	Detail    []string
	Log       []string
	LogScroll int
	Job       *Job
	Confirm   *Confirm
	Status    string
	Quit      bool
}

const maxLogLines = 2000

func New() Model { return Model{Screen: ScreenDashboard} }

// FilteredProjects applies the current filter.
func (m Model) FilteredProjects() []ProjectRow {
	if m.Filter == "" {
		return m.Projects
	}
	f := strings.ToLower(m.Filter)
	var out []ProjectRow
	for _, p := range m.Projects {
		if strings.Contains(strings.ToLower(p.Name), f) || strings.Contains(strings.ToLower(p.Path), f) {
			out = append(out, p)
		}
	}
	return out
}

// SelectedProject returns the row under the cursor.
func (m Model) SelectedProject() (ProjectRow, bool) {
	ps := m.FilteredProjects()
	if m.Selected < 0 || m.Selected >= len(ps) {
		return ProjectRow{}, false
	}
	return ps[m.Selected], true
}

func (m *Model) clampSelected() {
	n := len(m.FilteredProjects())
	if n == 0 {
		m.Selected = 0
		return
	}
	if m.Selected >= n {
		m.Selected = n - 1
	}
	if m.Selected < 0 {
		m.Selected = 0
	}
}

// Update applies a message and returns the effects to run.
func (m Model) Update(msg Msg) (Model, []Effect) {
	switch msg := msg.(type) {
	case KeyMsg:
		return m.updateKey(msg)
	case RefreshMsg:
		m.Projects = msg.Projects
		m.Detail = msg.Detail
		if msg.Err != nil {
			m.Status = msg.Err.Error()
		}
		m.clampSelected()
		return m, nil
	case JobEventMsg:
		return m.updateJob(msg)
	case TickMsg:
		if m.Job != nil && m.Job.Running {
			return m, nil
		}
		return m, []Effect{Refresh{}}
	}
	return m, nil
}

func (m Model) updateKey(k KeyMsg) (Model, []Effect) {
	if k.Type == KeyCtrlC {
		m.Quit = true
		return m, nil
	}
	if m.Confirm != nil {
		switch {
		case k.Type == KeyRune && (k.Rune == 'y' || k.Rune == 'Y'):
			spec := m.Confirm.Spec
			m.Confirm = nil
			m.Job = &Job{Kind: spec.Kind, Project: spec.Project, Running: true, Started: time.Now()}
			return m, []Effect{StartJob{Spec: spec}}
		case k.Type == KeyEsc || (k.Type == KeyRune && (k.Rune == 'n' || k.Rune == 'N')):
			m.Confirm = nil
		}
		return m, nil
	}
	if m.Filtering {
		switch {
		case k.Type == KeyEsc:
			m.Filtering = false
			m.Filter = ""
		case k.Type == KeyEnter:
			m.Filtering = false
		case k.Type == KeyBackspace:
			if r := []rune(m.Filter); len(r) > 0 {
				m.Filter = string(r[:len(r)-1])
			}
		case k.Type == KeyRune:
			m.Filter += string(k.Rune)
		case k.Type == KeyUp:
			m.Selected--
		case k.Type == KeyDown:
			m.Selected++
		}
		m.clampSelected()
		return m, nil
	}
	switch m.Screen {
	case ScreenHelp:
		if k.Type == KeyEsc || (k.Type == KeyRune && k.Rune == '?') {
			m.Screen = ScreenDashboard
		}
		return m, nil
	case ScreenLog:
		switch {
		case k.Type == KeyEsc:
			m.Screen = ScreenDashboard
		case k.Type == KeyRune && k.Rune == 'j':
			m.LogScroll++
		case k.Type == KeyRune && k.Rune == 'k':
			if m.LogScroll > 0 {
				m.LogScroll--
			}
		case k.Type == KeyRune && k.Rune == 'G':
			m.LogScroll = len(m.Log)
		case k.Type == KeyRune && k.Rune == 'q':
			m.Quit = true
		}
		return m, nil
	}

	busy := m.Job != nil && m.Job.Running
	switch {
	case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
		m.Selected++
	case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
		m.Selected--
	case k.Type == KeyRune && k.Rune == 'g':
		m.Selected = 0
	case k.Type == KeyRune && k.Rune == 'G':
		m.Selected = len(m.FilteredProjects()) - 1
	case k.Type == KeyRune && k.Rune == '/':
		m.Filtering = true
	case k.Type == KeyRune && k.Rune == 'r':
		if row, ok := m.SelectedProject(); ok {
			if busy {
				m.Status = "job running: wait for it to finish"
			} else {
				m.Confirm = &Confirm{
					Title: "release " + row.Name + "?",
					Lines: []string{
						"tag:     " + row.NextTag,
						"targets: " + strings.Join(row.Targets, ", "),
						"bumps, builds, signs, tags and publishes",
					},
					Spec: JobSpec{Kind: "release", Project: row.Name, Path: row.Path, Tag: row.NextTag},
				}
			}
		}
	case k.Type == KeyRune && k.Rune == 'v':
		if row, ok := m.SelectedProject(); ok {
			if busy {
				m.Status = "job running: wait for it to finish"
			} else {
				m.Job = &Job{Kind: "verify", Project: row.Name, Running: true, Started: time.Now()}
				return m, []Effect{StartJob{Spec: JobSpec{Kind: "verify", Project: row.Name, Path: row.Path, Tag: row.Latest}}}
			}
		}
	case k.Type == KeyRune && k.Rune == 'l':
		m.Screen = ScreenLog
		m.LogScroll = len(m.Log)
	case k.Type == KeyRune && k.Rune == '?':
		m.Screen = ScreenHelp
	case k.Type == KeyRune && k.Rune == 'q':
		if busy {
			m.Status = "job running: wait, or Ctrl-C to quit"
		} else {
			m.Quit = true
		}
	}
	m.clampSelected()
	return m, nil
}

func (m Model) updateJob(msg JobEventMsg) (Model, []Effect) {
	if m.Job == nil {
		return m, nil
	}
	switch msg.Kind {
	case "log":
		m.Log = append(m.Log, msg.Line)
		if len(m.Log) > maxLogLines {
			m.Log = m.Log[len(m.Log)-maxLogLines:]
		}
		m.LogScroll = len(m.Log)
	case "step":
		m.Job.Step = msg.Line
	case "done":
		m.Job.Running = false
		m.Job.Err = msg.Err
		if msg.Err != nil {
			m.Status = m.Job.Kind + " failed: " + msg.Err.Error()
		} else {
			m.Status = m.Job.Kind + " finished: " + m.Job.Project
		}
		return m, []Effect{Refresh{}}
	}
	return m, nil
}
