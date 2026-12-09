package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/flockyn/devtrack/internal/event"
)

// previewTitle is the title of the report preview.
const previewTitle = "Preview"

// splitWidth is the narrowest terminal that shows the preview beside the list.
const splitWidth = 100

// previewKeys are the preview's key hints.
var previewKeys = [][][2]string{{{"↑↓", "select"}, {"r", "run daily"}, {"p esc", "close"}, {"q", "quit"}}}

// onPreviewKey handles a key while the preview is open.
func (m Model) onPreviewKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		m.sel = max(0, m.sel-1)
	case "down", "j":
		m.sel = max(0, min(m.sel+1, len(m.events)-1))
	case "r":
		m.previewing, m.report = false, ""
		return m.open(runTitle, m.deps.Run)
	case "p", "esc":
		m.previewing, m.report = false, ""
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

// previewView is the day's report section beside the list, or across the
// whole width on a terminal narrower than splitWidth.
func (m Model) previewView() string {
	width := m.width()
	var b strings.Builder
	b.WriteString(m.header(previewTitle))
	if width < splitWidth {
		b.WriteString(strings.Join(m.reportLines(width), "\n") + "\n")
	} else {
		b.WriteString(m.style.summary(m.events) + "\n")
		b.WriteString(m.style.rule.Render(strings.Repeat("─", width)) + "\n")
		leftWidth := width/2 - 2
		left := strings.Split(strings.TrimSuffix(m.list(false, leftWidth), "\n"), "\n")
		right := m.reportLines(width - leftWidth - 3)
		for i := range max(len(left), len(right)) {
			l := lineAt(left, i)
			b.WriteString(l + strings.Repeat(" ", max(0, leftWidth-lipgloss.Width(l))) +
				m.style.rule.Render(" │ ") + lineAt(right, i) + "\n")
		}
	}
	b.WriteString("\n" + m.statusLine(true) + "\n")
	b.WriteString(m.hints(previewKeys))
	return b.String()
}

// reportLines is the report section cut to width, the line that came from
// the selected entry marked with an accent bar and a background.
func (m Model) reportLines(width int) []string {
	s := m.style
	lines := strings.Split(strings.TrimRight(m.report, "\n"), "\n")
	mark := -1
	if m.sel < len(m.events) {
		mark = reportLine(lines, m.events[m.sel])
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		l = cut(l, width-2)
		switch {
		case i == mark:
			out[i] = s.accent.Background(colorSelect).Render("▌") + s.r.NewStyle().Background(colorSelect).Render(" "+l)
		case strings.HasPrefix(l, "#"):
			out[i] = "  " + s.title.Render(l)
		default:
			out[i] = "  " + l
		}
	}
	return out
}

// reportLine is the index of the first of lines that came from e, the one
// with its text or subject, or -1.
func reportLine(lines []string, e event.Event) int {
	text, _ := entryText(e)
	if text == "" {
		return -1
	}
	for i, l := range lines {
		if strings.Contains(l, text) {
			return i
		}
	}
	return -1
}
