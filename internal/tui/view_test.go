package tui

import (
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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

// plain returns styles without colour.
func plain() styles { return newStyles(lipgloss.NewRenderer(io.Discard)) }

func TestSummaryCountsTheDayPerKind(t *testing.T) {
	note := func(kind, from, to string) event.Event {
		return event.Event{Type: event.Note, Kind: kind, Text: "x", TimeFrom: from, TimeTo: to}
	}
	commit := event.Event{Type: event.Commit, Subject: "x"}
	tests := []struct {
		name string
		evs  []event.Event
		want string
	}{
		{"one of each", []event.Event{note("work", "", ""), commit, note("meeting", "10:00", "11:00"), note("blocker", "", "")},
			"4 entries · ● 1 commit · ● 1h meeting · ● 1 blocker"},
		{"meetings as their total time", []event.Event{note("meeting", "09:00", "09:30"), note("meeting", "13:00", "14:15")},
			"2 entries · ● 1h45m meeting"},
		{"meetings without a time", []event.Event{note("meeting", "", ""), note("meeting", "", "")},
			"2 entries · ● 2 meetings"},
		{"plurals", []event.Event{commit, commit, {Type: event.Push}, note("next", "", ""), note("next", "", "")},
			"5 entries · ● 2 commits · ● 1 push · ● 2 next steps"},
		{"work alone", []event.Event{note("work", "", "")}, "1 entry"},
		{"none", nil, "No entries on this day."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, plain().summary(tt.evs))
		})
	}
}

func TestSummaryAndARuleFollowTheHeader(t *testing.T) {
	view := sized(t, newModel(t, twoEntries()), 80).View()
	assert.Equal(t, "2 entries · ● 1 commit", line(view, 2))
	assert.Equal(t, strings.Repeat("─", 80), line(view, 3))
}
