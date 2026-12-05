package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/flockyn/devtrack/internal/event"
)

// Deps is what the view reads and runs; the caller wires it to the store
// and the pipeline.
type Deps struct {
	Day func(ctx context.Context, day time.Time) ([]event.Event, error)
}

// Model is the Today view.
type Model struct {
	ctx    context.Context
	deps   Deps
	style  styles
	day    time.Time
	events []event.Event
	note   string // the last outcome or error, shown under the list
}

// New returns the view opened on day, styled through r.
func New(ctx context.Context, deps Deps, day time.Time, r *lipgloss.Renderer) Model {
	return Model{ctx: ctx, deps: deps, style: newStyles(r), day: day}
}

// dayMsg is a loaded day.
type dayMsg struct {
	day    time.Time
	events []event.Event
	err    error
}

// Init loads the day.
func (m Model) Init() tea.Cmd { return m.load() }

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
	if msg, ok := msg.(dayMsg); ok && msg.day.Equal(m.day) {
		m.events, m.note = byTime(msg.events, m.day.Location()), ""
		if msg.err != nil {
			m.note = "Error: " + msg.err.Error()
		}
	}
	return m, nil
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

// View renders the current screen.
func (m Model) View() string {
	var b strings.Builder
	b.WriteString(m.style.title.Render("DevTrack · "+m.day.Format("Mon 2006-01-02")) + "\n\n")
	if len(m.events) == 0 {
		b.WriteString(m.style.dim.Render("No entries on this day.") + "\n")
	}
	loc := m.day.Location()
	for _, e := range m.events {
		fmt.Fprintf(&b, "%s  %s  %s\n", m.style.time.Render(fmt.Sprintf("%-11s", e.When(loc))),
			m.style.kind.Render(fmt.Sprintf("%-8s", e.Label())), e.Describe())
	}
	if m.note != "" {
		b.WriteString("\n" + m.note + "\n")
	}
	return b.String()
}
