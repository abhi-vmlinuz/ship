package tui

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/doctor"
)

type Screen int

const (
	ScreenDashboard Screen = iota
	ScreenLog
	ScreenHelp
	ScreenRun
	ScreenSettings
	ScreenDoctor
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

// NotesMsg delivers the release notes preview.
type NotesMsg struct {
	Lines []string
}

// DoctorMsg delivers the result of the environment checks.
type DoctorMsg struct {
	Checks []doctor.Check
}

// SettingsMsg delivers loaded configuration for the settings screen.
type SettingsMsg struct {
	Global  config.Global
	Project *config.Project
	Path    string
	Err     error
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

// RefreshDoctor re-runs the environment checks.
type RefreshDoctor struct{}

// OpenSettings loads configuration for the settings screen.
type OpenSettings struct {
	Path string
}

// SaveSettings writes edited configuration back to disk.
type SaveSettings struct {
	Global  config.Global
	Project *config.Project
	Path    string
}

// StartJob launches a background job.
type StartJob struct {
	Spec JobSpec
}

// Abort cancels the running job.
type Abort struct{}

// JobSpec describes a job to run.
type JobSpec struct {
	Kind        string // "release", "verify" or "version"
	Project     string
	Path        string
	Tag         string
	Bump        string
	Targets     string
	Draft       bool
	DryRun      bool
	Resume      bool
	PublishOnly bool
	NoCommit    bool
	NotesFile   string
}

// StepRow is one pipeline step on the run screen.
type StepRow struct {
	Name   string
	Status string // pending, running, ok, failed
	Detail string
}

// TargetRow is one build target on the run screen.
type TargetRow struct {
	Name     string
	Status   string // queued, ok
	Artifact string
}

// RunView is the live release screen state.
type RunView struct {
	Project   string
	Tag       string
	Steps     []StepRow
	Targets   []TargetRow
	Artifacts []string
	Notes     []string
	Context   []string
	Done      bool
	Err       error
}

var pipelineSteps = []string{"preflight", "bump", "build", "package", "sign", "tag", "publish"}

// NewRunView seeds a run for a project.
func NewRunView(project, tag string, targets, context []string) *RunView {
	r := &RunView{Project: project, Tag: tag, Context: context}
	for _, s := range pipelineSteps {
		r.Steps = append(r.Steps, StepRow{Name: s, Status: "pending"})
	}
	for _, t := range targets {
		r.Targets = append(r.Targets, TargetRow{Name: t, Status: "queued"})
	}
	return r
}

var stepRE = regexp.MustCompile(`^\[\d+/\d+\] (\w+)(?: ok \(([^)]+)\)| failed: (.*))?$`)

// Apply folds one pipeline log line into the view.
func (r *RunView) Apply(line string) {
	if m := stepRE.FindStringSubmatch(line); m != nil {
		for i := range r.Steps {
			if r.Steps[i].Name != m[1] {
				continue
			}
			switch {
			case m[2] != "":
				r.Steps[i].Status = "ok"
				r.Steps[i].Detail = m[2]
			case m[3] != "":
				r.Steps[i].Status = "failed"
				r.Steps[i].Detail = m[3]
			default:
				r.Steps[i].Status = "running"
			}
		}
		return
	}
	if rest, ok := strings.CutPrefix(line, "built "); ok {
		bin, target, found := strings.Cut(rest, " for ")
		if found {
			for i := range r.Targets {
				if r.Targets[i].Name == target {
					r.Targets[i].Status = "ok"
					if r.Targets[i].Artifact == "" {
						r.Targets[i].Artifact = bin
					} else {
						r.Targets[i].Artifact += "," + bin
					}
				}
			}
		}
		return
	}
	if rest, ok := strings.CutPrefix(line, "packaged "); ok {
		r.Artifacts = append(r.Artifacts, rest)
		return
	}
	if rest, ok := strings.CutPrefix(line, "signed "); ok {
		r.Artifacts = append(r.Artifacts, rest+" (signed)")
	}
}

// Field is one row of an editable form.
type Field struct {
	Key     string
	Label   string
	Value   string
	Kind    string // text, toggle, choice
	Options []string
	Bool    bool
}

// Form is a modal editor for release options or a version.
type Form struct {
	Title    string
	Action   string // release, version
	Project  string
	Path     string
	Fields   []Field
	Selected int
	Editing  bool
}

func newReleaseForm(row ProjectRow) *Form {
	return &Form{
		Title:   "release " + row.Name,
		Action:  "release",
		Project: row.Name,
		Path:    row.Path,
		Fields: []Field{
			{Key: "bump", Label: "Bump", Kind: "choice", Value: "patch", Options: []string{"patch", "minor", "major"}},
			{Key: "tag", Label: "Tag (empty = from bump)", Kind: "text"},
			{Key: "targets", Label: "Targets", Kind: "text", Value: strings.Join(row.Targets, ",")},
			{Key: "draft", Label: "Draft", Kind: "toggle"},
			{Key: "dry-run", Label: "Dry run", Kind: "toggle"},
			{Key: "resume", Label: "Resume", Kind: "toggle"},
			{Key: "publish-only", Label: "Publish only", Kind: "toggle"},
			{Key: "no-commit", Label: "No commit", Kind: "toggle"},
			{Key: "notes", Label: "Notes file", Kind: "text"},
		},
	}
}

func newVersionForm(row ProjectRow) *Form {
	return &Form{
		Title:   "set version: " + row.Name,
		Action:  "version",
		Project: row.Name,
		Path:    row.Path,
		Fields:  []Field{{Key: "version", Label: "New version", Kind: "text"}},
	}
}

// Spec turns a release form into a job.
func (f *Form) Spec() JobSpec {
	spec := JobSpec{Kind: "release", Project: f.Project, Path: f.Path, Bump: "patch"}
	for _, fl := range f.Fields {
		switch fl.Key {
		case "bump":
			spec.Bump = fl.Value
		case "tag":
			spec.Tag = fl.Value
		case "targets":
			spec.Targets = fl.Value
		case "draft":
			spec.Draft = fl.Bool
		case "dry-run":
			spec.DryRun = fl.Bool
		case "resume":
			spec.Resume = fl.Bool
		case "publish-only":
			spec.PublishOnly = fl.Bool
		case "no-commit":
			spec.NoCommit = fl.Bool
		case "notes":
			spec.NotesFile = fl.Value
		}
	}
	return spec
}

// Settings is the configuration editor state.
type Settings struct {
	Selected int
	Editing  bool
	Global   config.Global
	Project  *config.Project
	Path     string
	Fields   []Field
}

// NewSettings builds the editor for the global config and an optional project.
func NewSettings(g config.Global, p *config.Project, path string) *Settings {
	s := &Settings{Global: g, Project: p, Path: path}
	s.rebuild()
	return s
}

func (s *Settings) rebuild() {
	s.Fields = []Field{
		{Key: "global.targets", Label: "global targets", Kind: "text", Value: strings.Join(s.Global.Build.Targets, ",")},
		{Key: "global.concurrency", Label: "global concurrency", Kind: "text", Value: fmt.Sprint(s.Global.Build.Concurrency)},
		{Key: "global.sign.key", Label: "global sign key", Kind: "text", Value: s.Global.Sign.Key},
		{Key: "global.sign.public_key", Label: "global public key", Kind: "text", Value: s.Global.Sign.PublicKey},
	}
	if s.Project == nil {
		return
	}
	p := s.Project
	s.Fields = append(s.Fields,
		Field{Key: "project.adapter", Label: "project adapter", Kind: "choice", Value: p.Build.Adapter, Options: []string{"go", "rust", "node", "python", "shell", "generic"}},
		Field{Key: "project.asset", Label: "project asset mode", Kind: "choice", Value: p.Build.Asset, Options: []string{"", "bundle", "per-bin"}},
		Field{Key: "project.targets", Label: "project targets", Kind: "text", Value: strings.Join(p.Build.Targets, ",")},
		Field{Key: "project.bins", Label: "project bins", Kind: "text", Value: strings.Join(p.Build.Bins, ",")},
		Field{Key: "project.payload", Label: "project payload", Kind: "text", Value: strings.Join(p.Payload.Files, ",")},
		Field{Key: "project.sign.key", Label: "project sign key", Kind: "text", Value: p.Sign.Key},
	)
}

func splitList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Apply writes a committed field value into the underlying config.
func (s *Settings) Apply(f Field) error {
	switch f.Key {
	case "global.targets":
		s.Global.Build.Targets = splitList(f.Value)
	case "global.concurrency":
		var n int
		if _, err := fmt.Sscanf(f.Value, "%d", &n); err != nil || n < 1 {
			return fmt.Errorf("concurrency must be a positive number")
		}
		s.Global.Build.Concurrency = n
	case "global.sign.key":
		s.Global.Sign.Key = f.Value
	case "global.sign.public_key":
		s.Global.Sign.PublicKey = f.Value
	case "project.adapter":
		s.Project.Build.Adapter = f.Value
	case "project.asset":
		s.Project.Build.Asset = f.Value
	case "project.targets":
		s.Project.Build.Targets = splitList(f.Value)
	case "project.bins":
		s.Project.Build.Bins = splitList(f.Value)
	case "project.payload":
		s.Project.Payload.Files = splitList(f.Value)
	case "project.sign.key":
		s.Project.Sign.Key = f.Value
	}
	return nil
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
	Form      *Form
	Run       *RunView
	Settings  *Settings
	Doctor    []doctor.Check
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

func (m *Model) appendLog(line string) {
	m.Log = append(m.Log, line)
	if len(m.Log) > maxLogLines {
		m.Log = m.Log[len(m.Log)-maxLogLines:]
	}
	m.LogScroll = len(m.Log)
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
	case NotesMsg:
		if m.Run != nil {
			m.Run.Notes = msg.Lines
		}
		return m, nil
	case DoctorMsg:
		m.Doctor = msg.Checks
		return m, nil
	case SettingsMsg:
		if msg.Err != nil {
			m.Status = msg.Err.Error()
			return m, nil
		}
		m.Settings = NewSettings(msg.Global, msg.Project, msg.Path)
		m.Screen = ScreenSettings
		return m, nil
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
	if m.Form != nil {
		return m.updateForm(k)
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
	case ScreenRun:
		switch {
		case k.Type == KeyEsc || (k.Type == KeyRune && k.Rune == 'q'):
			m.Screen = ScreenDashboard
		case k.Type == KeyRune && k.Rune == 'x':
			m.Status = "aborting job"
			return m, []Effect{Abort{}}
		case k.Type == KeyRune && k.Rune == 'l':
			m.Screen = ScreenLog
			m.LogScroll = len(m.Log)
		}
		return m, nil
	case ScreenDoctor:
		switch {
		case k.Type == KeyEsc:
			m.Screen = ScreenDashboard
		case k.Type == KeyRune && k.Rune == 'r':
			return m, []Effect{RefreshDoctor{}}
		}
		return m, nil
	case ScreenSettings:
		return m.updateSettings(k)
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
				m.Form = newReleaseForm(row)
			}
		}
	case k.Type == KeyRune && k.Rune == 'V':
		if row, ok := m.SelectedProject(); ok {
			m.Form = newVersionForm(row)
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
	case k.Type == KeyRune && k.Rune == 's':
		path := ""
		if row, ok := m.SelectedProject(); ok {
			path = row.Path
		}
		return m, []Effect{OpenSettings{Path: path}}
	case k.Type == KeyRune && k.Rune == 'd':
		m.Screen = ScreenDoctor
		return m, []Effect{RefreshDoctor{}}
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

func (m Model) updateForm(k KeyMsg) (Model, []Effect) {
	f := m.Form
	if f.Editing {
		switch {
		case k.Type == KeyEsc:
			f.Editing = false
		case k.Type == KeyEnter:
			f.Editing = false
		case k.Type == KeyBackspace:
			if r := []rune(f.Fields[f.Selected].Value); len(r) > 0 {
				f.Fields[f.Selected].Value = string(r[:len(r)-1])
			}
		case k.Type == KeyRune:
			f.Fields[f.Selected].Value += string(k.Rune)
		}
		return m, nil
	}
	switch {
	case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
		if f.Selected < len(f.Fields)-1 {
			f.Selected++
		}
	case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
		if f.Selected > 0 {
			f.Selected--
		}
	case k.Type == KeyEsc:
		m.Form = nil
	case k.Type == KeyRune && k.Rune == 'R':
		spec := f.Spec()
		if f.Action == "version" {
			spec = JobSpec{Kind: "version", Project: f.Project, Path: f.Path, Tag: f.Fields[0].Value}
		}
		m.Form = nil
		m.Job = &Job{Kind: spec.Kind, Project: spec.Project, Running: true, Started: time.Now()}
		if spec.Kind == "release" {
			m.Screen = ScreenRun
			targets := splitList(spec.Targets)
			m.Run = NewRunView(spec.Project, spec.Tag, targets, m.Detail)
		}
		return m, []Effect{StartJob{Spec: spec}}
	case k.Type == KeyEnter || k.Type == KeyRune && k.Rune == ' ':
		fl := &f.Fields[f.Selected]
		switch fl.Kind {
		case "toggle":
			fl.Bool = !fl.Bool
		case "choice":
			for i, o := range fl.Options {
				if o == fl.Value {
					fl.Value = fl.Options[(i+1)%len(fl.Options)]
					break
				}
			}
		case "text":
			if k.Type == KeyEnter {
				f.Editing = true
			}
		}
	}
	return m, nil
}

func (m Model) updateSettings(k KeyMsg) (Model, []Effect) {
	s := m.Settings
	if s == nil {
		return m, nil
	}
	if s.Editing {
		fl := &s.Fields[s.Selected]
		switch {
		case k.Type == KeyEsc:
			s.Editing = false
			s.rebuild()
		case k.Type == KeyEnter:
			if err := s.Apply(*fl); err != nil {
				m.Status = err.Error()
			} else {
				m.Status = "updated " + fl.Key
			}
			s.Editing = false
			s.rebuild()
		case k.Type == KeyBackspace:
			if r := []rune(fl.Value); len(r) > 0 {
				fl.Value = string(r[:len(r)-1])
			}
		case k.Type == KeyRune:
			fl.Value += string(k.Rune)
		}
		return m, nil
	}
	switch {
	case k.Type == KeyDown || (k.Type == KeyRune && k.Rune == 'j'):
		if s.Selected < len(s.Fields)-1 {
			s.Selected++
		}
	case k.Type == KeyUp || (k.Type == KeyRune && k.Rune == 'k'):
		if s.Selected > 0 {
			s.Selected--
		}
	case k.Type == KeyEsc:
		m.Screen = ScreenDashboard
		m.Settings = nil
	case k.Type == KeyRune && k.Rune == 'w':
		return m, []Effect{SaveSettings{Global: s.Global, Project: s.Project, Path: s.Path}}
	case k.Type == KeyEnter || (k.Type == KeyRune && k.Rune == ' '):
		fl := &s.Fields[s.Selected]
		switch fl.Kind {
		case "toggle":
			fl.Bool = !fl.Bool
			s.Apply(*fl)
		case "choice":
			for i, o := range fl.Options {
				if o == fl.Value {
					fl.Value = fl.Options[(i+1)%len(fl.Options)]
					break
				}
			}
			s.Apply(*fl)
		case "text":
			s.Editing = true
		}
	}
	return m, nil
}

func (m Model) updateJob(msg JobEventMsg) (Model, []Effect) {
	if m.Job == nil {
		return m, nil
	}
	switch msg.Kind {
	case "log":
		m.appendLog(msg.Line)
		if m.Run != nil {
			m.Run.Apply(msg.Line)
		}
	case "step":
		m.Job.Step = msg.Line
		m.appendLog(msg.Line)
		if m.Run != nil {
			m.Run.Apply(msg.Line)
		}
	case "done":
		m.Job.Running = false
		m.Job.Err = msg.Err
		if m.Run != nil {
			m.Run.Done = true
			m.Run.Err = msg.Err
		}
		if msg.Err != nil {
			m.Status = m.Job.Kind + " failed: " + msg.Err.Error()
		} else {
			m.Status = m.Job.Kind + " finished: " + m.Job.Project
		}
		return m, []Effect{Refresh{}}
	}
	return m, nil
}
