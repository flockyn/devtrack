package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/event"
)

// Roles of a segment of the quick-add line besides a kind's prefix.
const (
	roleTime    = "time"
	roleProject = "project"
)

// segment is a piece of the quick-add line and what the parser takes it
// for: "" for text, roleTime, roleProject, or the kind its prefix gives.
type segment struct {
	text, role string
}

// segments splits line into what the entry parser recognises: the kind's
// prefix and the trailing time range and #project. A line the parser
// refuses is all text.
func segments(line string) []segment {
	if line == "" {
		return nil
	}
	e, err := collector.ParseEntry(line)
	if err != nil {
		return []segment{{line, ""}}
	}
	roles := make([]string, len(line))
	if e.Kind != collector.KindWork {
		roles[strings.IndexFunc(line, func(r rune) bool { return !unicode.IsSpace(r) })] = e.Kind
	}
	spans := fieldSpans(line)
	trailing := boolInt(e.Project != "") + boolInt(e.TimeFrom != "")
	for _, sp := range spans[len(spans)-trailing:] {
		role := roleTime
		if line[sp[0]] == '#' {
			role = roleProject
		}
		for i := sp[0]; i < sp[1]; i++ {
			roles[i] = role
		}
	}
	return merge(line, roles)
}

// merge joins the runs of bytes of line with the same role into segments.
func merge(line string, roles []string) []segment {
	var out []segment
	start := 0
	for i := 1; i <= len(line); i++ {
		if i == len(line) || roles[i] != roles[start] {
			out, start = append(out, segment{line[start:i], roles[start]}), i
		}
	}
	return out
}

// segmentStyle is how a segment of role shows.
func (s styles) segmentStyle(role string) lipgloss.Style {
	switch role {
	case "":
		return s.r.NewStyle()
	case roleTime:
		return s.r.NewStyle().Foreground(colorCommit)
	case roleProject:
		return s.accent
	}
	return s.kind(role).Bold(true)
}

// prompt is the quick-add line with what the parser recognises coloured and
// the cursor at its place, scrolled sideways to keep the cursor in view.
func (m Model) prompt() string {
	s, line := m.style, m.input.Value()
	head := s.title.Render("add ›") + " "
	room := max(1, m.width()-lipgloss.Width(head))
	cursor := s.r.NewStyle().Reverse(true)
	if line == "" {
		return head + cursor.Render(" ") + s.dim.Render(cut(m.input.Placeholder, room-1))
	}
	// One cell per rune and its role, then a blank cell for a cursor at the end.
	var cells []segment
	for _, seg := range segments(line) {
		for _, r := range seg.text {
			cells = append(cells, segment{string(r), seg.role})
		}
	}
	cells = append(cells, segment{" ", ""})
	pos := min(m.input.Position(), len(cells)-1)
	from, used := pos, lipgloss.Width(cells[pos].text)
	for from > 0 && used+lipgloss.Width(cells[from-1].text) <= room {
		from--
		used += lipgloss.Width(cells[from].text)
	}
	to := pos + 1
	for to < len(cells) && used+lipgloss.Width(cells[to].text) <= room {
		used += lipgloss.Width(cells[to].text)
		to++
	}
	var b strings.Builder
	b.WriteString(head)
	for i := from; i < to; i++ {
		st := s.segmentStyle(cells[i].role)
		if i == pos {
			st = cursor
		}
		b.WriteString(st.Render(cells[i].text))
	}
	return b.String()
}

// legendWidth is the width of the parse panel's right column.
const legendWidth = 36

// parsePanel is what the add will store, as the entry parser reads the line,
// beside the prefixes and the known projects that match.
func (m Model) parsePanel() string {
	s := m.style
	left, failure := m.parsed()
	leftWidth := m.width() - legendWidth - 3
	stacked := leftWidth < 30
	rightWidth := legendWidth
	if stacked {
		rightWidth = m.width()
	}
	right := []string{
		s.dim.Render("prefixes"),
		s.kind(collector.KindMeeting).Render("@") + " meeting  " + s.kind(collector.KindBlocker).Render("!") +
			" blocker  " + s.kind(collector.KindNext).Render(">") + " next step",
		s.dim.Render("projects"),
		cut(strings.Join(m.matches(), "  "), rightWidth),
	}
	head := ""
	if failure != "" {
		head = s.r.NewStyle().Width(m.width()).Render(failure) + "\n"
	}
	if stacked {
		leftWidth = m.width()
	}
	for i, l := range left {
		left[i] = cut(l, leftWidth)
	}
	if stacked {
		return head + strings.Join(append(left, right...), "\n") + "\n"
	}
	return head + s.sideBySide(left, right, leftWidth)
}

// sideBySide is left, padded to leftWidth, and right in two columns split
// by a rule.
func (s styles) sideBySide(left, right []string, leftWidth int) string {
	at := func(lines []string, i int) string {
		if i < len(lines) {
			return lines[i]
		}
		return ""
	}
	var b strings.Builder
	for i := range max(len(left), len(right)) {
		l := at(left, i)
		b.WriteString(l + strings.Repeat(" ", max(0, leftWidth-lipgloss.Width(l))) + s.rule.Render(" │ ") + at(right, i) + "\n")
	}
	return b.String()
}

// parsed is the line's kind, text, time and project as the parser reads
// them, or else the parser's error as failure.
func (m Model) parsed() (lines []string, failure string) {
	s := m.style
	label := func(name string) string { return fmt.Sprintf("%-9s", name) }
	line := m.input.Value()
	e, err := collector.ParseEntry(line)
	if err != nil {
		if strings.TrimSpace(line) == "" {
			return []string{s.dim.Render("Type an entry: its parse shows here.")}, ""
		}
		return nil, label("error") + s.kind(collector.KindBlocker).Render(err.Error())
	}
	kind := s.kind(e.Kind).Render(e.Kind)
	if e.Kind != collector.KindWork {
		kind += s.dim.Render(" from " + strings.TrimSpace(line)[:1])
	}
	when, project := s.dim.Render("–"), s.dim.Render("–")
	if e.TimeFrom != "" {
		when = s.segmentStyle(roleTime).Render(e.TimeFrom+"-"+e.TimeTo) + s.dim.Render(" "+hours(duration(e.TimeFrom, e.TimeTo)))
	}
	if e.Project != "" {
		project = s.accent.Render(e.Project)
		if c := m.completion(); c != "" {
			project += s.dim.Render("  tab: " + c)
		}
	}
	return []string{label("kind") + kind, label("text") + e.Text, label("time") + when, label("project") + project}, ""
}

// pending is the entry the quick-add line would add, at the time of day it
// would be stored at, while the parser takes the line.
func (m Model) pending() (event.Event, bool) {
	if !m.adding {
		return event.Event{}, false
	}
	e, err := collector.ParseEntry(m.input.Value())
	if err != nil {
		return event.Event{}, false
	}
	now := m.now().In(m.day.Location())
	at := time.Date(m.day.Year(), m.day.Month(), m.day.Day(), now.Hour(), now.Minute(), 0, 0, m.day.Location())
	return e.Note(at), true
}

// typedProject is the #project being typed and where it is in the line:
// the last field, or the one before a trailing time range the parser takes.
func (m Model) typedProject() (typed string, span [2]int, ok bool) {
	line := m.input.Value()
	spans := fieldSpans(line)
	for back := 1; back <= min(2, len(spans)); back++ {
		sp := spans[len(spans)-back]
		field := line[sp[0]:sp[1]]
		if !strings.HasPrefix(field, "#") {
			continue
		}
		if back == 2 {
			if e, err := collector.ParseEntry(line); err != nil || e.Project != field[1:] || e.TimeFrom == "" {
				return "", span, false
			}
		}
		return field[1:], sp, true
	}
	return "", span, false
}

// matches are the known projects that start as the typed #project does, or
// all of them when none is typed.
func (m Model) matches() []string {
	typed, _, _ := m.typedProject()
	var out []string
	for _, p := range m.projects {
		if strings.HasPrefix(p, typed) {
			out = append(out, p)
		}
	}
	return out
}

// completion is what tab completes the typed #project to: the start the
// matching projects share, or "" when that adds nothing or the typed name
// is already a known project.
func (m Model) completion() string {
	typed, _, ok := m.typedProject()
	if !ok || slices.Contains(m.projects, typed) {
		return ""
	}
	matches := m.matches()
	if len(matches) == 0 {
		return ""
	}
	shared := matches[0]
	for _, p := range matches[1:] {
		for !strings.HasPrefix(p, shared) {
			shared = shared[:len(shared)-1]
		}
	}
	for !utf8.ValidString(shared) {
		shared = shared[:len(shared)-1]
	}
	if shared == typed {
		return ""
	}
	return shared
}

// boolInt is 1 when b, else 0.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// fieldSpans returns the start and end of each space-separated field of s.
func fieldSpans(s string) [][2]int {
	var spans [][2]int
	start := -1
	for i, r := range s {
		switch {
		case unicode.IsSpace(r) && start >= 0:
			spans, start = append(spans, [2]int{start, i}), -1
		case !unicode.IsSpace(r) && start < 0:
			start = i
		}
	}
	if start >= 0 {
		spans = append(spans, [2]int{start, len(s)})
	}
	return spans
}
