package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/flockyn/devtrack/internal/collector"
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
// the cursor at its place.
func (m Model) prompt() string {
	s, line, pos := m.style, m.input.Value(), m.input.Position()
	var b strings.Builder
	b.WriteString(s.title.Render("add ›") + " ")
	cursor := s.r.NewStyle().Reverse(true)
	at := 0 // the byte offset of the cursor
	for i, r := range []rune(line) {
		if i == pos {
			break
		}
		at += utf8.RuneLen(r)
	}
	start := 0
	for _, seg := range segments(line) {
		end := start + len(seg.text)
		st := s.segmentStyle(seg.role)
		if at >= start && at < end {
			_, size := utf8.DecodeRuneInString(line[at:])
			b.WriteString(st.Render(line[start:at]) + cursor.Render(line[at:at+size]) + st.Render(line[at+size:end]))
		} else {
			b.WriteString(st.Render(seg.text))
		}
		start = end
	}
	if at >= len(line) {
		b.WriteString(cursor.Render(" "))
	}
	if line == "" {
		b.WriteString(s.dim.Render(m.input.Placeholder))
	}
	return b.String()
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
