package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/event"
)

// Deps is what the view reads and runs; the caller wires it to the store
// and the pipeline.
type Deps struct {
	Day func(ctx context.Context, day time.Time) ([]event.Event, error)
	Add func(ctx context.Context, day time.Time, line string) error // parses and adds one entry
	// Preview returns the day's report section, merged without the LLM.
	Preview func(ctx context.Context, day time.Time) (string, error)
	Run     func(ctx context.Context, day time.Time) (string, error)          // the daily run; returns its log
	Status  func(ctx context.Context, day time.Time) (string, error)          // the day is not used
	Remove  func(ctx context.Context, target event.Event) error               // removes a manual entry
	Save    func(ctx context.Context, day time.Time, e collector.Entry) error // adds the form's entry
	// Edit gives the manual entry target the form's fields.
	Edit func(ctx context.Context, target event.Event, e collector.Entry) error
	// Projects returns the repos and aliases known around day, which the
	// form suggests.
	Projects func(ctx context.Context, day time.Time) ([]string, error)
	Count    func(ctx context.Context, day time.Time) (int, error) // the day's number of entries
	// Reported returns when the daily run reported each day, by YYYY-MM-DD.
	Reported func(ctx context.Context) (map[string]time.Time, error)
	// Config returns the config file's path, as Settings shows it, and its text.
	Config func() (path string, data []byte, err error)
	// SaveConfig writes data over the config file read as was, refusing
	// with config.ErrChanged when it changed since, unless force.
	SaveConfig func(was, data []byte, force bool) error
	Install    func(ctx context.Context) (string, error) // runs devtrack install; returns its output
	LookupEnv  func(name string) (string, bool)          // reads the environment env: secrets name
	// Reload reads the config again for the other calls, once Settings saved it.
	Reload func() error
}

// Model is the Today view.
type Model struct {
	ctx          context.Context
	deps         Deps
	style        styles
	day          time.Time
	events       []event.Event
	sel          int    // the index of the selected entry
	note         string // the last outcome or error, shown under the list
	adding       bool   // the quick-add prompt is open
	delete       bool   // the note asks to confirm deleting the selected entry
	form         *form  // the open entry form, if any
	formOnly     bool   // the form alone, which quits once closed
	formLine     string // the quick-add line the form was opened from, which esc returns to
	panel        string // the title of the open text panel, if any
	body         string // the open text panel's text
	scroll       int    // the first line of the open panel's text that shows
	input        textinput.Model
	cols         int       // the terminal's width, 0 until it is known
	height       int       // the terminal's height, 0 until it is known
	top          int       // the first of the list's rows that shows
	counts       [2]int    // the entries of the day before and the day after
	countErr     [2]error  // why a count could not be read
	counted      [2]bool   // whether each count was read
	reported     time.Time // when the daily run reported the day; zero if not
	reportedErr  error     // why the reported days could not be read
	projects     []string  // the known projects, which quick add completes
	settings     *settings // the open Settings screen, if any
	settingsOnly bool      // Settings alone, which quits once left
	fatal        error     // why the model quit at once
	now          func() time.Time
}

// New returns the view opened on day, styled for stdout.
func New(ctx context.Context, deps Deps, day time.Time) Model {
	in := textinput.New()
	in.Placeholder = "@ meeting, ! blocker, > next; HH:MM-HH:MM #project"
	in.Cursor.SetMode(cursor.CursorStatic)
	return Model{ctx: ctx, deps: deps, style: newStyles(lipgloss.DefaultRenderer()), day: day, input: in, now: time.Now}
}

// panelMsg is text to show in a panel, or why it could not be made.
type panelMsg struct {
	title, body string
	err         error
	reload      bool // read the day again, as the panel's call may change it
}

// WithRenderer returns m styled through r, whose color profile applies.
func (m Model) WithRenderer(r *lipgloss.Renderer) Model {
	m.style = newStyles(r)
	return m
}

// addedMsg is the outcome of a quick add.
type addedMsg struct {
	text string
	err  error
}

// dayMsg is a loaded day, with the entries of the day before and after,
// when it was reported, and why any of them could not be read.
type dayMsg struct {
	day         time.Time
	events      []event.Event
	counts      [2]int
	countErr    [2]error
	counted     [2]bool
	reported    time.Time
	reportedErr error
	err         error
}

// Init loads the day, or for the form alone its project suggestions.
func (m Model) Init() tea.Cmd {
	if m.formOnly {
		return m.loadProjects()
	}
	if m.settingsOnly {
		_, cmd := m.openSettings()
		return cmd
	}
	return m.load()
}

// load reads the model's day and counts the entries of its neighbours,
// leaving out the day after today; on a day after today it reads nothing.
func (m Model) load() tea.Cmd {
	ctx, day, read, count, reported := m.ctx, m.day, m.deps.Day, m.deps.Count, m.deps.Reported
	today, future := m.daysAgo() <= 0, m.daysAgo() < 0
	return func() tea.Msg {
		if future {
			return dayMsg{day: day}
		}
		evs, err := read(ctx, day)
		msg := dayMsg{day: day, events: evs, err: err}
		for i, offset := range []int{-1, 1} {
			if count != nil && (offset < 0 || !today) {
				msg.counts[i], msg.countErr[i] = count(ctx, day.AddDate(0, 0, offset))
				msg.counted[i] = true
			}
		}
		if reported != nil {
			var days map[string]time.Time
			days, msg.reportedErr = reported(ctx)
			msg.reported = days[day.Format(time.DateOnly)]
		}
		return msg
	}
}

// Update handles a key or a finished load, then scrolls the list to keep
// the selected row in view and the open panel within its text.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	if n, ok := next.(Model); ok && n.settings == nil && !n.settingsOnly && !n.formOnly {
		n.top = n.listTop()
		if n.panel == "" {
			n.scroll = 0
		} else {
			text, room := n.panelText()
			_, n.scroll = n.scrollLines(text, n.scroll, room)
		}
		next = n
	}
	return next, cmd
}

// update handles a key or a finished load.
func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.cols, m.height = msg.Width, msg.Height
		m.showMark()
	case tea.KeyMsg:
		return m.onKeyMsg(msg)
	case configMsg:
		return m.onConfig(msg)
	case configSavedMsg, installedMsg:
		return m.onSettingsMsg(msg)
	case panelMsg:
		return m.onPanel(msg)
	case deletedMsg:
		m.note = done("Deleted", msg.text)
		if msg.err != nil {
			m.note = errNote(msg.err)
		}
		return m, m.load()
	case projectsMsg:
		m.projects = msg
		if m.form != nil {
			m.form.inputs[fieldProject].SetSuggestions(msg)
		}
	case savedMsg:
		if msg.err != nil {
			m.note = errNote(msg.err)
			return m, nil
		}
		m.note = msg.note
		return m.closeForm()
	case addedMsg:
		if msg.err != nil {
			m.note = errNote(msg.err)
			return m, nil
		}
		m.closePrompt()
		m.note = done("Added", msg.text)
		return m, m.load()
	case dayMsg:
		if msg.day.Equal(m.day) {
			m.events, m.counts, m.countErr = byTime(msg.events, m.day.Location()), msg.counts, msg.countErr
			m.counted = msg.counted
			m.reported, m.reportedErr = msg.reported, msg.reportedErr
			m.sel = max(0, min(m.sel, len(m.events)-1))
			if msg.err != nil {
				m.note = errNote(msg.err)
			}
		}
	}
	return m, nil
}

// onKeyMsg passes a key to the open prompt, form, panel or preview, or else
// to the list; ctrl+c quits from any of them, though with unsaved Settings
// only once asked to save, discard or stay.
func (m Model) onKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch s := m.settings; {
	case msg.Type == tea.KeyCtrlC && s != nil && s.dialog != leaveDialog && !s.requestLeave():
		return m, nil
	case msg.Type == tea.KeyCtrlC:
		return m, tea.Quit
	case m.settings != nil:
		return m.onSettingsKey(msg)
	case m.adding:
		return m.onAddKey(msg)
	case m.delete:
		return m.onDeleteKey(msg)
	case m.form != nil:
		return m.onFormKey(msg)
	case m.panel == previewTitle:
		return m.onPreviewKey(msg)
	case m.panel != "":
		return m.onPanelKey(msg)
	}
	return m.onKey(msg)
}

// onPanel opens the panel msg is for, or notes its error, and reads the day
// again when msg asks to.
func (m Model) onPanel(msg panelMsg) (tea.Model, tea.Cmd) {
	m.note = ""
	if msg.err != nil {
		if msg.body == "" {
			m.note = errNote(msg.err)
			return m, nil
		}
		msg.body += "\n" + errNote(msg.err) + "\n"
	}
	m.panel, m.body, m.scroll = msg.title, msg.body, 0
	m.showMark()
	if msg.reload {
		return m, m.load()
	}
	return m, nil
}

// onKey handles a key on the day's list.
func (m Model) onKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "left", "h":
		return m.moveDay(-1)
	case "right", "l":
		return m.moveDay(1)
	case "up", "k", "down", "j":
		m.moveSel(msg.String())
	case "a":
		return m.openForm(newForm(m.day, event.Event{}))
	case "e":
		e, ok := m.selected()
		if !ok {
			m.note = "Only manual entries can be edited."
			return m, nil
		}
		return m.openForm(editForm(e))
	case "i":
		m.adding, m.note = true, ""
		if m.projects == nil {
			return m, tea.Batch(m.input.Focus(), m.loadProjects())
		}
		return m, m.input.Focus()
	case "d":
		e, ok := m.selected()
		if !ok {
			m.note = "Only manual entries can be deleted."
			return m, nil
		}
		m.delete, m.note = true, fmt.Sprintf("Delete %q? y/n", e.Text)
	case "p":
		return m.open(previewTitle, m.deps.Preview, false)
	case "r":
		return m.open(runTitle, m.deps.Run, true)
	case "s":
		return m.open("Status", m.deps.Status, false)
	case "c":
		return m.openSettings()
	case "?":
		m.panel, m.body, m.note = "Help", help, ""
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

// moveSel moves the selection up or down for key, within the day's entries.
func (m *Model) moveSel(key string) {
	if key == "up" || key == "k" {
		m.sel = max(0, m.sel-1)
		return
	}
	m.sel = max(0, min(m.sel+1, len(m.events)-1))
}

// runTitle is the title of the daily run's panel.
const runTitle = "Daily run"

// help is the Help panel's text.
const help = `←/→  previous and next day; → stops at today
↑/↓  select an entry
a    add an entry in a form: tab completes the kind
     and project
i    quick add: @ meeting, ! blocker, > next step,
     then HH:MM-HH:MM and #project at the end
e    edit the selected entry
d    delete the selected entry
p    preview the day's report section
r    run daily for the day
s    show the status
c    settings: see and change the config file
?    help
q    quit; esc closes a panel, the form or the prompt
`

// The key hints of each view, in groups: a key and what it does.
var (
	listKeys = [][][2]string{
		{{"←→", "day"}, {"↑↓", "select"}},
		{{"i", "quick add"}, {"a", "form"}, {"e", "edit"}, {"d", "delete"}},
		{{"p", "preview"}, {"r", "run"}, {"s", "status"}, {"c", "settings"}},
		{{"?", "help"}, {"q", "quit"}},
	}
	formKeys   = [][][2]string{{{"tab ↑↓", "field"}, {"enter", "save"}, {"esc", "cancel"}}}
	addKeys    = [][][2]string{{{"enter", "add"}, {"tab", "complete"}, {"ctrl+f", "form"}, {"esc", "cancel"}}}
	panelKeys  = [][][2]string{{{"↑↓ pgup pgdn home end", "scroll"}, {"esc", "back"}, {"q", "quit"}}}
	deleteKeys = [][][2]string{{{"y", "delete"}, {"any other key", "cancel"}}}
)

// open runs fn for the day in the background and shows its text in a
// panel called title, then reads the day again when reload.
func (m Model) open(title string, fn func(context.Context, time.Time) (string, error), reload bool) (tea.Model, tea.Cmd) {
	m.note = title + "…"
	ctx, day := m.ctx, m.day
	return m, func() tea.Msg {
		body, err := fn(ctx, day)
		return panelMsg{title: title, body: body, err: err, reload: reload}
	}
}

// onPanelKey handles a key while a panel is open.
func (m Model) onPanelKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k", "down", "j", "pgup", "pgdown", "home", "end":
		m.scrollBy(msg.String())
	case "esc":
		m.panel, m.body = "", ""
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

// scrollBy scrolls the open panel's text a line, a page, or to its top or
// end for key; Update keeps it within the text.
func (m *Model) scrollBy(key string) {
	text, room := m.panelText()
	page := max(1, room-2)
	switch key {
	case "up", "k":
		m.scroll--
	case "down", "j":
		m.scroll++
	case "pgup":
		m.scroll -= page
	case "pgdown":
		m.scroll += page
	case "home":
		m.scroll = 0
	case "end":
		m.scroll = len(text)
	}
}

// projectsMsg is the known projects the form suggests.
type projectsMsg []string

// savedMsg is the outcome of saving the form: a note to show, or an error.
type savedMsg struct {
	note string
	err  error
}

// closeForm closes the form and reads the day again, or quits the form alone.
func (m Model) closeForm() (tea.Model, tea.Cmd) {
	m.form, m.formLine = nil, ""
	if m.formOnly {
		return m, tea.Quit
	}
	return m, m.load()
}

// openForm opens f and loads the projects it suggests.
func (m Model) openForm(f *form) (tea.Model, tea.Cmd) {
	m.form, m.note = f, ""
	return m, m.loadProjects()
}

// loadProjects reads the projects the form suggests.
func (m Model) loadProjects() tea.Cmd {
	ctx, day, projects := m.ctx, m.day, m.deps.Projects
	return func() tea.Msg {
		names, _ := projects(ctx, day) // an error only leaves the form without suggestions
		return projectsMsg(names)
	}
}

// save adds the form's entry, or gives the note it edits its fields.
func (m Model) save() tea.Cmd {
	e, day, err := m.form.entry(m.day)
	if err != nil {
		return func() tea.Msg { return savedMsg{err: err} }
	}
	ctx, deps := m.ctx, m.deps
	if t := m.form.target; t != nil {
		return func() tea.Msg { return savedMsg{note: done("Updated", e.Text), err: deps.Edit(ctx, *t, e)} }
	}
	return func() tea.Msg { return savedMsg{note: done("Added", e.Text), err: deps.Save(ctx, day, e)} }
}

// onFormKey handles a key in the entry form.
func (m Model) onFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.note = ""
		if line := m.formLine; line != "" {
			m.form, m.formLine, m.adding = nil, "", true
			m.input.SetValue(line)
			return m, m.input.Focus()
		}
		return m.closeForm()
	case tea.KeyTab:
		return m, m.form.tab(msg)
	case tea.KeyDown:
		return m, m.form.move(1)
	case tea.KeyShiftTab, tea.KeyUp:
		return m, m.form.move(-1)
	case tea.KeyEnter:
		return m, m.save()
	}
	return m, m.form.update(msg)
}

// deletedMsg is the outcome of a delete.
type deletedMsg struct {
	text string
	err  error
}

// selected returns the selected entry when it is a manual one.
func (m Model) selected() (event.Event, bool) {
	if m.sel >= len(m.events) || m.events[m.sel].Type != event.Note {
		return event.Event{}, false
	}
	return m.events[m.sel], true
}

// onDeleteKey deletes the selected entry on y, if it is still a manual
// one, and cancels on any other key.
func (m Model) onDeleteKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.delete, m.note = false, ""
	target, ok := m.selected()
	if msg.String() != "y" || !ok {
		return m, nil
	}
	ctx, remove := m.ctx, m.deps.Remove
	return m, func() tea.Msg { return deletedMsg{text: target.Text, err: remove(ctx, target)} }
}

// onAddKey handles a key in the quick-add prompt.
func (m Model) onAddKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.closePrompt()
		return m, nil
	case tea.KeyEnter:
		ctx, day, line, add := m.ctx, m.day, m.input.Value(), m.deps.Add
		e, _ := collector.ParseEntry(line) // the add reports the error
		return m, func() tea.Msg { return addedMsg{text: e.Text, err: add(ctx, day, line)} }
	case tea.KeyTab:
		if c := m.completion(); c != "" {
			_, span, _ := m.typedProject()
			line := m.input.Value()
			m.input.SetValue(line[:span[0]+1] + c + line[span[1]:])
			m.input.SetCursor(utf8.RuneCountInString(line[:span[0]+1] + c))
		}
		return m, nil
	case tea.KeyCtrlF:
		line := m.input.Value()
		e, err := collector.ParseEntry(line)
		if err != nil {
			e = collector.Entry{Kind: collector.KindWork, Text: strings.TrimSpace(line)}
		}
		m.closePrompt()
		m.formLine = line
		return m.openForm(newForm(m.day, e.Note(m.day)))
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// closePrompt closes the quick-add prompt and empties it.
func (m *Model) closePrompt() {
	m.adding = false
	m.input.Reset()
	m.input.Blur()
}

// moveDay moves to the day n days away and loads it, though never past today.
func (m Model) moveDay(n int) (tea.Model, tea.Cmd) {
	if n > m.daysAgo() {
		return m, nil
	}
	m.day, m.events, m.sel, m.note = m.day.AddDate(0, 0, n), nil, 0, ""
	return m, m.load()
}

// daysAgo is how many days before today the open day is.
func (m Model) daysAgo() int {
	loc := m.day.Location()
	now := m.now().In(loc)
	date := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	return int(date(now).Sub(date(m.day)).Hours() / 24)
}

// byTime returns evs sorted by the time they show: a note's range start,
// else the event's clock time.
func byTime(evs []event.Event, loc *time.Location) []event.Event {
	evs = slices.Clone(evs)
	slices.SortStableFunc(evs, func(a, b event.Event) int {
		return strings.Compare(a.When(loc), b.When(loc))
	})
	return evs
}

// errPrefix starts the note of an error.
const errPrefix = "Error: "

// errNote is how an error shows in the status line or in a panel.
func errNote(err error) string { return errPrefix + err.Error() }

// done is the note of an outcome: what was done to the entry text.
func done(what, text string) string { return fmt.Sprintf("✓ %s %q", what, text) }
