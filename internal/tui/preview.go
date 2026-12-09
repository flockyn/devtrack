package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/flockyn/devtrack/internal/event"
)

// previewTitle is the title of the report preview.
const previewTitle = "Preview"

// splitWidth is the narrowest terminal that shows the preview beside the list.
const splitWidth = 100

// previewKeys are the preview's key hints.
var previewKeys = [][][2]string{{{"↑↓", "select"}, {"pgup pgdn home end", "scroll"}, {"r", "run daily"}, {"p esc", "close"}, {"q", "quit"}}}

// onPreviewKey handles a key while the preview is open.
func (m Model) onPreviewKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k", "down", "j":
		m.moveSel(msg.String())
		m.showMark()
	case "pgup", "pgdown", "home", "end":
		m.scrollBy(msg.String())
	case "r":
		m.panel, m.body = "", ""
		return m.open(runTitle, m.deps.Run, true)
	case "p", "esc":
		m.panel, m.body = "", ""
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

// showMark scrolls the preview to keep its marked line in view.
func (m *Model) showMark() {
	if m.panel != previewTitle {
		return
	}
	if mark := m.mark(); mark >= 0 {
		text, room := m.panelText()
		_, m.scroll = m.scrolled(pane{lines: text, sel: mark, top: m.scroll}, room)
	}
}

// previewView is the day's report section beside the list, or across the
// whole width on a terminal narrower than splitWidth.
func (m Model) previewView() string {
	head, foot := m.previewFrame()
	text, room := m.panelText()
	report, _ := m.scrollLines(text, m.scroll, room)
	if m.width() < splitWidth {
		return m.frame(screen{head, strings.Join(report, "\n"), "", foot})
	}
	left, _ := m.listRows(false, m.leftWidth(), room)
	left = padTo(left, room) // the column rule runs down the body
	return m.frame(screen{head, m.style.sideBySide(left, report, m.leftWidth()), "", foot})
}

// previewFrame is what shows around the preview: the header, with the
// summary and a rule when the list is beside it, and the status line and keys.
func (m Model) previewFrame() (head, foot string) {
	head = m.header(previewTitle)
	if m.width() >= splitWidth {
		head += m.style.summary(m.events) + "\n" + m.style.rule.Render(strings.Repeat("─", m.width())) + "\n"
	}
	return head, "\n" + m.statusLine(true) + "\n" + m.hints(previewKeys)
}

// leftWidth is the width of the list beside the preview.
func (m Model) leftWidth() int { return m.width()/2 - 2 }

// reportWidth is the width of the report section: beside the list, or
// across the whole width.
func (m Model) reportWidth() int {
	if m.width() < splitWidth {
		return m.width()
	}
	return m.width() - m.leftWidth() - 3
}

// reportLines is the report section cut to width, the line that came from
// the selected entry marked with an accent bar and a background.
func (m Model) reportLines(width int) []string {
	s := m.style
	lines := m.bodyLines()
	mark := m.mark()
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

// mark is the index of the report's line that came from the selected
// entry, or -1.
func (m Model) mark() int {
	if m.sel >= len(m.events) {
		return -1
	}
	return reportLine(m.bodyLines(), m.events[m.sel])
}

// bodyLines is the open panel's text, a line each, without trailing blank ones.
func (m Model) bodyLines() []string { return strings.Split(strings.TrimRight(m.body, "\n"), "\n") }

// reportLine is the index of the first of lines that came from e, the one
// with its text or subject that is not a heading, or -1.
func reportLine(lines []string, e event.Event) int {
	text, _ := entryText(e)
	if text == "" {
		return -1
	}
	for i, l := range lines {
		if !strings.HasPrefix(l, "#") && strings.Contains(l, text) {
			return i
		}
	}
	return -1
}
