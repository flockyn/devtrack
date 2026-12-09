package tui

import (
	"io"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"
)

// ansi256 returns styles rendered for a 256-colour terminal.
func ansi256() styles {
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.ANSI256)
	return newStyles(r)
}

func TestEachKindHasItsColour(t *testing.T) {
	s := ansi256()
	tests := map[string]string{
		"commit":  "38;5;111",
		"merge":   "38;5;111",
		"meeting": "38;5;183",
		"blocker": "38;5;209",
		"next":    "38;5;115",
	}
	for kind, want := range tests {
		assert.Contains(t, s.kind(kind).Render("x"), want, kind)
	}
	assert.NotContains(t, s.kind("work").Render("x"), "\x1b[38", "work keeps the default text colour")
}

func TestAccentDimAndRuleColours(t *testing.T) {
	s := ansi256()
	assert.Contains(t, s.accent.Render("x"), "38;5;214")
	assert.Contains(t, s.title.Render("x"), "38;5;214")
	assert.Contains(t, s.dim.Render("x"), "38;5;245")
	assert.Contains(t, s.rule.Render("x"), "38;5;241")
}
