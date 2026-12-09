package tui

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/flockyn/devtrack/internal/collector"
)

// The palette: one accent, one colour per kind, and two greys.
const (
	colorAccent  = lipgloss.Color("214")
	colorCommit  = lipgloss.Color("111")
	colorMeeting = lipgloss.Color("183")
	colorBlocker = lipgloss.Color("209")
	colorNext    = lipgloss.Color("115")
	colorDim     = lipgloss.Color("245")
	colorRule    = lipgloss.Color("241")
	colorSelect  = lipgloss.Color("236") // the selected row's background
)

// styles are the view's styles, made by one renderer so that its color
// profile, such as none under NO_COLOR, applies to all of them.
type styles struct {
	title, time, dim, accent, rule lipgloss.Style
	r                              *lipgloss.Renderer
}

func newStyles(r *lipgloss.Renderer) styles {
	return styles{
		title:  r.NewStyle().Bold(true).Foreground(colorAccent),
		time:   r.NewStyle().Foreground(colorDim),
		dim:    r.NewStyle().Foreground(colorDim),
		accent: r.NewStyle().Foreground(colorAccent),
		rule:   r.NewStyle().Foreground(colorRule),
		r:      r,
	}
}

// kind returns the style of a note's kind or a Git event's type: work in
// the default text colour, every Git event in the commit colour.
func (s styles) kind(label string) lipgloss.Style {
	switch label {
	case collector.KindWork:
		return s.r.NewStyle()
	case collector.KindMeeting:
		return s.r.NewStyle().Foreground(colorMeeting)
	case collector.KindBlocker:
		return s.r.NewStyle().Foreground(colorBlocker)
	case collector.KindNext:
		return s.r.NewStyle().Foreground(colorNext)
	}
	return s.r.NewStyle().Foreground(colorCommit)
}
