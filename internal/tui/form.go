package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/event"
)

// The form's fields, in the order they show.
const (
	fieldKind = iota
	fieldText
	fieldTime
	fieldProject
	fieldDate
)

var fieldLabels = []string{"Kind", "Text", "Time", "Project", "Date"}

// form is the full entry form: one input per field.
type form struct {
	inputs []textinput.Model
	focus  int
	target *event.Event // the note an edit changes; nil when adding
}

// newForm returns a form filled from e, its date on day.
func newForm(day time.Time, e event.Event) *form {
	f := &form{inputs: make([]textinput.Model, len(fieldLabels)), focus: fieldText}
	for i, label := range fieldLabels {
		in := textinput.New()
		in.Prompt = fmt.Sprintf("%-9s", label)
		in.Cursor.SetMode(cursor.CursorStatic)
		in.ShowSuggestions = true
		f.inputs[i] = in
	}
	kind := e.Kind
	if kind == "" {
		kind = collector.KindWork
	}
	f.inputs[fieldKind].SetValue(kind)
	f.inputs[fieldKind].SetSuggestions(collector.Kinds)
	f.inputs[fieldText].SetValue(e.Text)
	if e.TimeFrom != "" {
		f.inputs[fieldTime].SetValue(e.TimeFrom + "-" + e.TimeTo)
	}
	f.inputs[fieldTime].Placeholder = "HH:MM-HH:MM"
	f.inputs[fieldProject].SetValue(e.Project)
	f.inputs[fieldDate].SetValue(day.Format(time.DateOnly))
	f.inputs[fieldDate].Placeholder = "YYYY-MM-DD"
	f.inputs[fieldText].Focus()
	return f
}

// editForm returns a form that edits the note target. It has no date, as
// an edit keeps the note on its day.
func editForm(target event.Event) *form {
	f := newForm(target.Time, target)
	f.inputs, f.target = f.inputs[:fieldDate], &target
	return f
}

// tab completes the focused field from its suggestions, or else moves to
// the next field.
func (f *form) tab(msg tea.KeyMsg) tea.Cmd {
	in := &f.inputs[f.focus]
	if s := in.CurrentSuggestion(); s != "" && s != in.Value() {
		return f.update(msg)
	}
	return f.move(1)
}

// move focuses the field n fields away, wrapping around.
func (f *form) move(n int) tea.Cmd {
	f.inputs[f.focus].Blur()
	f.focus = (f.focus + n + len(f.inputs)) % len(f.inputs)
	return f.inputs[f.focus].Focus()
}

// update passes msg to the focused input.
func (f *form) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	f.inputs[f.focus], cmd = f.inputs[f.focus].Update(msg)
	return cmd
}

// entry returns the form's entry and its day at the clock of at, or why
// they are not valid.
func (f *form) entry(at time.Time) (collector.Entry, time.Time, error) {
	value := func(i int) string { return strings.TrimSpace(f.inputs[i].Value()) }
	e := collector.Entry{Text: value(fieldText), Project: strings.TrimPrefix(value(fieldProject), "#")}
	var err error
	if e.Kind, err = collector.ParseKind(value(fieldKind)); err != nil {
		return e, at, err
	}
	if e.Text == "" {
		return e, at, collector.ErrNoText
	}
	if r := value(fieldTime); r != "" {
		if e.TimeFrom, e.TimeTo, err = collector.ParseTimeRange(r); err != nil {
			return e, at, err
		}
	}
	if f.target != nil {
		return e, at, nil
	}
	d, err := time.ParseInLocation(time.DateOnly, value(fieldDate), at.Location())
	if err != nil {
		return e, at, fmt.Errorf("invalid date %q: use YYYY-MM-DD", value(fieldDate))
	}
	day := time.Date(d.Year(), d.Month(), d.Day(), at.Hour(), at.Minute(), at.Second(), 0, at.Location())
	return e, day, nil
}

// view renders the fields, the focused one marked.
func (f *form) view() string {
	var b strings.Builder
	for i, in := range f.inputs {
		mark := "  "
		if i == f.focus {
			mark = "> "
		}
		b.WriteString(mark + in.View() + "\n")
	}
	return b.String()
}

// NewForm returns the entry form alone, filled from e and dated day.
// Saving it or esc quits.
func NewForm(ctx context.Context, deps Deps, day time.Time, e event.Event) Model {
	m := New(ctx, deps, day)
	m.form, m.formOnly = newForm(day, e), true
	return m
}
