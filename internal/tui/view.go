package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/event"
)

// tallied is the order of the kinds the summary counts, with their plurals.
var tallied = []struct{ kind, one, many string }{
	{string(event.Commit), "commit", "commits"},
	{string(event.Merge), "merge", "merges"},
	{string(event.Push), "push", "pushes"},
	{string(event.Checkout), "checkout", "checkouts"},
	{string(event.Rewrite), "rewrite", "rewrites"},
	{collector.KindMeeting, "meeting", "meetings"},
	{collector.KindBlocker, "blocker", "blockers"},
	{collector.KindNext, "next step", "next steps"},
}

// summary is the day's number of entries, then each kind's but work's, with
// meetings as their total time when they have one.
func (s styles) summary(evs []event.Event) string {
	if len(evs) == 0 {
		return s.dim.Render("No entries on this day.")
	}
	counts, minutes := map[string]int{}, 0
	for _, e := range evs {
		counts[e.Label()]++
		if e.Kind == collector.KindMeeting {
			minutes += duration(e.TimeFrom, e.TimeTo)
		}
	}
	parts := []string{plural(len(evs), "entry", "entries")}
	for _, k := range tallied {
		n := counts[k.kind]
		if n == 0 {
			continue
		}
		label := plural(n, k.one, k.many)
		if k.kind == collector.KindMeeting && minutes > 0 {
			label = hours(minutes) + " meeting"
		}
		parts = append(parts, s.kind(k.kind).Render("●")+" "+label)
	}
	return strings.Join(parts, s.dim.Render(" · "))
}

// plural is n and the noun one or many to suit it.
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// duration is the minutes from one "HH:MM" to another, 0 when either is not one.
func duration(from, to string) int {
	start, err1 := time.Parse("15:04", from)
	end, err2 := time.Parse("15:04", to)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(end.Sub(start).Minutes())
}

// hours writes minutes as "1h", "1h30m" or "45m".
func hours(minutes int) string {
	h, m := minutes/60, minutes%60
	switch {
	case h == 0:
		return fmt.Sprintf("%dm", m)
	case m == 0:
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh%dm", h, m)
}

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
	b.WriteString(m.style.summary(m.events) + "\n")
	b.WriteString(m.style.rule.Render(strings.Repeat("─", m.width())) + "\n")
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
