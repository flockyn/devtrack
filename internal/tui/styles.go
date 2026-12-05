package tui

import "github.com/charmbracelet/lipgloss"

// styles are the view's styles, made by one renderer so that its color
// profile, such as none under NO_COLOR, applies to all of them.
type styles struct {
	title, time, kind, dim lipgloss.Style
}

func newStyles(r *lipgloss.Renderer) styles {
	return styles{
		title: r.NewStyle().Bold(true).Foreground(lipgloss.Color("62")),
		time:  r.NewStyle().Foreground(lipgloss.Color("244")),
		kind:  r.NewStyle().Foreground(lipgloss.Color("62")),
		dim:   r.NewStyle().Foreground(lipgloss.Color("241")),
	}
}
