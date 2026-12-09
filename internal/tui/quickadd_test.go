package tui

import (
	"context"
	"io"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"
)

func TestSegmentsMarkWhatTheParserRecognises(t *testing.T) {
	tests := []struct {
		line string
		want []segment
	}{
		{"! Waiting for review 14:00-15:00 #app", []segment{
			{"!", "blocker"}, {" Waiting for review ", ""}, {"14:00-15:00", roleTime}, {" ", ""}, {"#app", roleProject},
		}},
		{"@standup 09:00-09:15", []segment{{"@", "meeting"}, {"standup ", ""}, {"09:00-09:15", roleTime}}},
		{"> Ship it #ap", []segment{{">", "next"}, {" Ship it ", ""}, {"#ap", roleProject}}},
		{"Review #12 backlog", []segment{{"Review #12 backlog", ""}}},
		{"Fix #123", []segment{{"Fix #123", ""}}},
		{"Late 25:00-26:00", []segment{{"Late 25:00-26:00", ""}}},
		{"#app", []segment{{"#app", ""}}},
		{"", nil},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			assert.Equal(t, tt.want, segments(tt.line))
		})
	}
}

// colourModel returns a model on twoEntries rendered for a 256-colour terminal.
func colourModel(t *testing.T) Model {
	t.Helper()
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.ANSI256)
	m := New(context.Background(), twoEntries().deps(), tuesday).WithRenderer(r)
	return do(t, m, m.Init())
}

func TestThePromptColoursWhatItRecognises(t *testing.T) {
	m := typeText(t, press(t, colourModel(t), key("i")), "! Waiting 14:00-15:00 #app")
	view := m.View()

	assert.Contains(t, view, "38;5;209m!")
	assert.Contains(t, view, "38;5;111m14:00-15:00")
	assert.Contains(t, view, "38;5;214m#app")

	m = typeText(t, press(t, newModel(t, twoEntries()), key("i")), "! Waiting 14:00-15:00 #app")
	assert.Contains(t, m.View(), "\nadd › ! Waiting 14:00-15:00 #app \n", "plain under NO_COLOR, the cursor at the end")
}
