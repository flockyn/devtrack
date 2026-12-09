package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"

	"github.com/flockyn/devtrack/internal/event"
)

// sized returns m after the terminal reports width columns.
func sized(t *testing.T, m Model, width int) Model {
	t.Helper()
	next, cmd := m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
	return do(t, next.(Model), cmd)
}

// line returns the view's line i.
func line(view string, i int) string { return strings.Split(view, "\n")[i] }

func TestHeaderShowsTheViewAndTheDayStripWithCounts(t *testing.T) {
	f := &fake{days: map[string][]event.Event{
		"2026-11-30": {{Type: event.Note, Kind: "work", Text: "a"}, {Type: event.Note, Kind: "work", Text: "b"}},
		"2026-12-01": {{Type: event.Note, Time: at(8, 0), Kind: "work", Text: "c"}},
	}}
	m := sized(t, newModel(t, f), 80)

	head := line(m.View(), 0)
	assert.True(t, strings.HasPrefix(head, "devtrack › Today "), head)
	assert.True(t, strings.HasSuffix(head, "‹ Mon 30 2  [Tue 01 1]  Wed 02 –  ›"), head)
	assert.Equal(t, 80, len([]rune(head)), "the strip is right-aligned")
}

func TestHeaderAddsTheOpenPanelAsABreadcrumb(t *testing.T) {
	tests := map[string]string{"i": "Quick add", "?": "Help", "a": "Add", "s": "Status"}
	for k, want := range tests {
		m := press(t, sized(t, newModel(t, twoEntries()), 80), key(k))
		assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Today › "+want+" "), line(m.View(), 0))
	}
	m := press(t, newModel(t, twoEntries()), key("e"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Today › Edit "), line(m.View(), 0))
}
