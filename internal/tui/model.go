package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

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
}

// Model is the Today view.
type Model struct {
	ctx      context.Context
	deps     Deps
	style    styles
	day      time.Time
	events   []event.Event
	sel      int    // the index of the selected entry
	note     string // the last outcome or error, shown under the list
	adding   bool   // the quick-add prompt is open
	delete   bool   // the note asks to confirm deleting the selected entry
	form     *form  // the open entry form, if any
	formOnly bool   // the form alone, which quits once closed
	panel    string // the title of the open text panel, if any
	body     string // the open text panel's text
	input    textinput.Model
}

// New returns the view opened on day, styled for stdout.
func New(ctx context.Context, deps Deps, day time.Time) Model {
	in := textinput.New()
	in.Prompt = "Add: "
	in.Placeholder = "@ meeting, ! blocker, > next; HH:MM-HH:MM #project"
	in.Cursor.SetMode(cursor.CursorStatic)
	return Model{ctx: ctx, deps: deps, style: newStyles(lipgloss.DefaultRenderer()), day: day, input: in}
}

// panelMsg is text to show in a panel, or why it could not be made.
type panelMsg struct {
	title, body string
	err         error
}

// WithRenderer returns m styled through r, whose color profile applies.
func (m Model) WithRenderer(r *lipgloss.Renderer) Model {
	m.style = newStyles(r)
	return m
}

// addedMsg is the outcome of a quick add.
type addedMsg struct{ err error }

// dayMsg is a loaded day.
type dayMsg struct {
	day    time.Time
	events []event.Event
	err    error
}

// Init loads the day, or for the form alone its project suggestions.
func (m Model) Init() tea.Cmd {
	if m.formOnly {
		return m.loadProjects()
	}
	return m.load()
}

// load reads the model's day.
func (m Model) load() tea.Cmd {
	ctx, day, read := m.ctx, m.day, m.deps.Day
	return func() tea.Msg {
		evs, err := read(ctx, day)
		return dayMsg{day: day, events: evs, err: err}
	}
}

// Update handles a key or a finished load.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		if m.adding {
			return m.onAddKey(msg)
		}
		if m.delete {
			return m.onDeleteKey(msg)
		}
		if m.form != nil {
			return m.onFormKey(msg)
		}
		if m.panel != "" {
			return m.onPanelKey(msg)
		}
		return m.onKey(msg)
	case panelMsg:
		m.note = ""
		if msg.err != nil {
			if msg.body == "" {
				m.note = errNote(msg.err)
				return m, nil
			}
			msg.body += "\n" + errNote(msg.err) + "\n"
		}
		m.panel, m.body = msg.title, msg.body
	case deletedMsg:
		m.note = "Deleted."
		if msg.err != nil {
			m.note = errNote(msg.err)
		}
		return m, m.load()
	case projectsMsg:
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
		m.note = "Added."
		return m, m.load()
	case dayMsg:
		if msg.day.Equal(m.day) {
			m.events = byTime(msg.events, m.day.Location())
			m.sel = max(0, min(m.sel, len(m.events)-1))
			if msg.err != nil {
				m.note = errNote(msg.err)
			}
		}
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
	case "up", "k":
		m.sel = max(0, m.sel-1)
	case "down", "j":
		m.sel = max(0, min(m.sel+1, len(m.events)-1))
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
		return m, m.input.Focus()
	case "d":
		e, ok := m.selected()
		if !ok {
			m.note = "Only manual entries can be deleted."
			return m, nil
		}
		m.delete, m.note = true, fmt.Sprintf("Delete %q? y/n", e.Text)
	case "p":
		return m.open("Preview", m.deps.Preview)
	case "r":
		return m.open("Daily run", m.deps.Run)
	case "s":
		return m.open("Status", m.deps.Status)
	case "?":
		m.panel, m.body, m.note = "Help", help, ""
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

// help is the Help panel's text.
const help = `←/→  previous and next day
↑/↓  select an entry
a    add an entry in a form: tab completes the kind and project
i    quick add: @ meeting, ! blocker, > next step,
     then HH:MM-HH:MM and #project at the end
e    edit the selected entry
d    delete the selected entry
p    preview the day's report section
r    run daily for the day
s    show the status
?    help
q    quit; esc closes a panel, the form or the prompt
`

// formHints is the key line under the form.
const formHints = "tab/↑/↓ field · enter save · esc cancel"

// hints is the key line under the list.
const hints = "←/→ day · ↑/↓ select · a add · i quick add · e edit · d delete · ? help · q quit"

// open runs fn for the day in the background and shows its text in a
// panel called title.
func (m Model) open(title string, fn func(context.Context, time.Time) (string, error)) (tea.Model, tea.Cmd) {
	m.note = title + "…"
	ctx, day := m.ctx, m.day
	return m, func() tea.Msg {
		body, err := fn(ctx, day)
		return panelMsg{title: title, body: body, err: err}
	}
}

// onPanelKey handles a key while a panel is open.
func (m Model) onPanelKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.panel, m.body = "", ""
	case "q":
		return m, tea.Quit
	}
	return m, nil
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
	m.form = nil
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
		return func() tea.Msg { return savedMsg{note: "Updated.", err: deps.Edit(ctx, *t, e)} }
	}
	return func() tea.Msg { return savedMsg{note: "Added.", err: deps.Save(ctx, day, e)} }
}

// onFormKey handles a key in the entry form.
func (m Model) onFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.note = ""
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
type deletedMsg struct{ err error }

// selected returns the selected entry when it is a manual one.
func (m Model) selected() (event.Event, bool) {
	if m.sel >= len(m.events) || m.events[m.sel].Type != event.Note {
		return event.Event{}, false
	}
	return m.events[m.sel], true
}

// onDeleteKey deletes the selected entry on y and cancels on any other key.
func (m Model) onDeleteKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.delete, m.note = false, ""
	if msg.String() != "y" {
		return m, nil
	}
	ctx, target, remove := m.ctx, m.events[m.sel], m.deps.Remove
	return m, func() tea.Msg { return deletedMsg{err: remove(ctx, target)} }
}

// onAddKey handles a key in the quick-add prompt.
func (m Model) onAddKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.closePrompt()
		return m, nil
	case tea.KeyEnter:
		ctx, day, line, add := m.ctx, m.day, m.input.Value(), m.deps.Add
		return m, func() tea.Msg { return addedMsg{err: add(ctx, day, line)} }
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

// moveDay moves to the day n days away and loads it.
func (m Model) moveDay(n int) (tea.Model, tea.Cmd) {
	m.day, m.events, m.sel, m.note = m.day.AddDate(0, 0, n), nil, 0, ""
	return m, m.load()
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

// errNote is how an error shows under the list or in a panel.
func errNote(err error) string { return "Error: " + err.Error() }

// title is the screen's heading line with what, if any, before the day.
func (m Model) title(what string) string {
	return m.style.title.Render("DevTrack · "+what+m.day.Format("Mon 2006-01-02")) + "\n\n"
}

// View renders the current screen.
func (m Model) View() string {
	if m.formOnly && m.form == nil {
		return ""
	}
	var b strings.Builder
	if m.panel != "" {
		b.WriteString(m.title(m.panel + " · "))
		b.WriteString(m.body)
		b.WriteString("\n" + m.style.dim.Render("esc back") + "\n")
		return b.String()
	}
	if m.form != nil {
		what := "Add · "
		if m.form.target != nil {
			what = "Edit · "
		}
		b.WriteString(m.title(what))
		b.WriteString(m.form.view())
		if m.note != "" {
			b.WriteString("\n" + m.note + "\n")
		}
		b.WriteString("\n" + m.style.dim.Render(formHints) + "\n")
		return b.String()
	}
	b.WriteString(m.title(""))
	if len(m.events) == 0 {
		b.WriteString(m.style.dim.Render("No entries on this day.") + "\n")
	}
	loc := m.day.Location()
	for i, e := range m.events {
		mark := "  "
		if i == m.sel {
			mark = "> "
		}
		fmt.Fprintf(&b, "%s%s  %s  %s\n", mark, m.style.time.Render(fmt.Sprintf("%-11s", e.When(loc))),
			m.style.kind(e.Label()).Render(fmt.Sprintf("%-8s", e.Label())), e.Describe())
	}
	if m.note != "" {
		b.WriteString("\n" + m.note + "\n")
	}
	if m.adding {
		b.WriteString("\n" + m.input.View() + "\n")
	}
	b.WriteString("\n" + m.style.dim.Render(hints) + "\n")
	return b.String()
}
