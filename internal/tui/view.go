package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// defaultWidth is the width the view assumes until the terminal reports one.
const defaultWidth = 80

// width returns the terminal's width, or defaultWidth before it is known.
func (m Model) width() int {
	if m.cols > 0 {
		return m.cols
	}
	return defaultWidth
}

// header is the screen's first line: the view and the open panel, crumb,
// on the left and the day strip on the right.
func (m Model) header(crumb string) string {
	sep := m.style.rule.Render(" › ")
	left := m.style.title.Render("devtrack") + sep + "Today"
	if crumb != "" {
		left += sep + crumb
	}
	right := m.strip()
	gap := max(1, m.width()-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right + "\n\n"
}

// strip is the day before, the open day and the day after, each with its
// number of entries.
func (m Model) strip() string {
	day := func(offset, n int) string {
		count := "–"
		if n > 0 {
			count = strconv.Itoa(n)
		}
		return m.day.AddDate(0, 0, offset).Format("Mon 02") + " " + m.style.dim.Render(count)
	}
	open := m.style.title.Render("[" + day(0, len(m.events)) + "]")
	return m.style.rule.Render("‹ ") + day(-1, m.counts[0]) + "  " + open + "  " +
		day(1, m.counts[1]) + m.style.rule.Render("  ›")
}

// View renders the current screen.
func (m Model) View() string {
	if m.formOnly && m.form == nil {
		return ""
	}
	var b strings.Builder
	if m.panel != "" {
		b.WriteString(m.header(m.panel))
		b.WriteString(m.body)
		b.WriteString("\n" + m.style.dim.Render("esc back") + "\n")
		return b.String()
	}
	if m.form != nil {
		crumb := "Add"
		if m.form.target != nil {
			crumb = "Edit"
		}
		b.WriteString(m.header(crumb))
		b.WriteString(m.form.view())
		if m.note != "" {
			b.WriteString("\n" + m.note + "\n")
		}
		b.WriteString("\n" + m.style.dim.Render(formHints) + "\n")
		return b.String()
	}
	crumb := ""
	if m.adding {
		crumb = "Quick add"
	}
	b.WriteString(m.header(crumb))
	if len(m.events) == 0 {
		b.WriteString(m.style.dim.Render("No entries on this day.") + "\n")
	}
	loc := m.day.Location()
	for i, e := range m.events {
		mark := "  "
		if i == m.sel {
			mark = "> "
		}
		fmt.Fprintf(&b, "%s%s  %s  %s\n", mark, m.style.time.Render(fmt.Sprintf("%-11s", e.When(loc))),
			m.style.kind(e.Label()).Render(fmt.Sprintf("%-8s", e.Label())), e.Describe())
	}
	if m.note != "" {
		b.WriteString("\n" + m.note + "\n")
	}
	if m.adding {
		b.WriteString("\n" + m.input.View() + "\n")
	}
	b.WriteString("\n" + m.style.dim.Render(hints) + "\n")
	return b.String()
}
