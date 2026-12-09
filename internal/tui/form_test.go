package tui

import (
	"context"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
)

func TestAOpensTheFormAndEnterSavesTheEntry(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := press(t, newModel(t, f), key("a"))
	require.Contains(t, m.View(), "Kind")
	require.Contains(t, m.View(), "2026-12-01", "the date starts on the day shown")

	m = typeText(t, m, "Review backlog")
	m = typeText(t, press(t, m, key("tab")), "09:00-10:30")
	m = typeText(t, press(t, m, key("tab")), "app")
	m = press(t, m, key("enter"))

	assert.Equal(t, []string{"2026-12-01 work|Review backlog|09:00-10:30|app"}, f.saved)
	assert.Contains(t, m.View(), `✓ Added "Review backlog"`)
	assert.Contains(t, m.View(), "Review backlog", "the day is read again")
	assert.NotContains(t, m.View(), "Kind")
}

func TestFormEscCancels(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("a")), "Draft")

	m = press(t, m, key("esc"))

	assert.Empty(t, f.saved)
	assert.NotContains(t, m.View(), "Kind")
}

// clear empties the focused input.
var clear = tea.KeyMsg{Type: tea.KeyCtrlU}

func TestFormRefusesAnInvalidEntryAndStaysOpen(t *testing.T) {
	tests := []struct {
		name string
		keys func(t *testing.T, m Model) Model
		want string
	}{
		{"unknown kind", func(t *testing.T, m Model) Model {
			return typeText(t, press(t, typeText(t, m, "Review"), key("up"), clear), "call")
		}, `unknown kind "call"`},
		{"no text", func(_ *testing.T, m Model) Model { return m }, "entry has no text"},
		{"time range", func(t *testing.T, m Model) Model {
			return typeText(t, press(t, typeText(t, m, "Review"), key("tab")), "11:00-10:00")
		}, "the end must be after the start"},
		{"date", func(t *testing.T, m Model) Model {
			return typeText(t, press(t, typeText(t, m, "Review"), key("tab"), key("tab"), key("tab"), clear), "tomorrow")
		}, `invalid date "tomorrow"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fake{days: map[string][]event.Event{}}
			m := press(t, tt.keys(t, press(t, newModel(t, f), key("a"))), key("enter"))

			assert.Empty(t, f.saved)
			assert.Contains(t, m.View(), tt.want)
			assert.Contains(t, m.View(), "Kind", "the form stays open")
		})
	}
}

func TestTabCompletesTheKindAndAKnownProject(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("a")), "Planning")
	m = typeText(t, press(t, m, key("up"), clear), "me")
	m = press(t, m, key("tab"))
	m = typeText(t, press(t, m, key("tab"), key("tab"), key("tab")), "sh")
	press(t, m, key("tab"), key("enter"))

	assert.Equal(t, []string{"2026-12-01 meeting|Planning|-|shop"}, f.saved)
}

func TestEEditsTheSelectedNote(t *testing.T) {
	f := twoEntries()
	m := press(t, newModel(t, f), key("e"))
	require.Contains(t, m.View(), "Edit")
	require.Contains(t, m.View(), "Text     Review backlog")
	assert.NotContains(t, m.View(), "Date", "an edit keeps the entry on its day")

	m = typeText(t, press(t, m, clear), "Review the backlog")
	m = press(t, m, key("enter"))

	assert.Equal(t, []string{"n1 work|Review the backlog|-|"}, f.edited)
	assert.Empty(t, f.saved)
	assert.Contains(t, m.View(), `✓ Updated "Review the backlog"`)
	assert.Contains(t, m.View(), "Review the backlog")
}

func TestTheFormSitsAboveTheFooterUnderTheList(t *testing.T) {
	for _, size := range sizes {
		width, height := size[0], size[1]
		m := sizedTo(t, newModel(t, twentyEntries()), width, height)
		for range 15 {
			m = press(t, m, key("down"))
		}
		m = press(t, m, key("e"))
		view := m.View()
		foot := formFoot(m)
		if !assertFrame(t, view, width, height, foot) {
			continue
		}
		above := strings.Split(view, "\n")[:height-len(splitLines(foot))]
		fields := splitLines(m.form.view())
		assert.Equal(t, fields, above[len(above)-len(fields):], "%dx%d: the form is last:\n%s", width, height, view)
		assert.Equal(t, "16", selectedRow(t, view), "%dx%d: the list shows the entry:\n%s", width, height, view)
	}
}

// formFoot is the form's footer: the status line when there is a status,
// then the key hints.
func formFoot(m Model) string {
	if m.note == "" {
		return "\n" + m.hints(formKeys)
	}
	return "\n" + m.statusLine(false) + "\n" + m.hints(formKeys)
}

func TestTheDeleteQuestionSitsAboveTheKeyHints(t *testing.T) {
	for _, size := range sizes {
		width, height := size[0], size[1]
		m := press(t, sizedTo(t, newModel(t, twoEntries()), width, height), key("d"))
		view := m.View()
		if assertFrame(t, view, width, height, "\n"+m.statusLine(true)+"\n"+m.hints(deleteKeys)) {
			assert.Contains(t, m.statusLine(true), `Delete "Review backlog"? y/n`)
		}
	}
}

func TestERefusesAGitEvent(t *testing.T) {
	m := press(t, newModel(t, twoEntries()), key("down"), key("e"))

	assert.Contains(t, m.View(), "Only manual entries can be edited.")
	assert.NotContains(t, m.View(), "Kind")
}

// newFormModel returns a form-only model on tuesday over f, filled from e.
func newFormModel(t *testing.T, f *fake, e event.Event) Model {
	t.Helper()
	m := New(context.Background(), f.deps(), tuesday).OnlyForm(e).WithRenderer(lipgloss.NewRenderer(io.Discard))
	return do(t, m, m.Init())
}

func TestOnlyFormSavesAndQuits(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, newFormModel(t, f, event.Event{Kind: "meeting", Project: "app"}), "Planning")
	require.Contains(t, m.View(), "Kind     meeting")

	_, cmd := m.Update(key("enter"))
	next, cmd := m.Update(cmd())

	assert.Equal(t, []string{"2026-12-01 meeting|Planning|-|app"}, f.saved)
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd())
	assert.Empty(t, next.(Model).View(), "nothing is left on the screen")
}

func TestOnlyFormEscQuitsWithoutSaving(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	_, cmd := newFormModel(t, f, event.Event{}).Update(key("esc"))

	assert.Empty(t, f.saved)
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd())
}
