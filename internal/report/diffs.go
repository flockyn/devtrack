package report

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/flockyn/devtrack/internal/diffs"
)

// changesLabel introduces the day's commit changes in the user prompt.
const changesLabel = "Changes of the day's commits, as context for describing the work. " +
	"Never quote code, file paths or identifiers from them:\n\n"

// changesContext returns the records rs as the user prompt gives them: the
// label, then each record as the push writes it, or "" without records.
func changesContext(rs []diffs.Record) string {
	if len(rs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(changesLabel)
	for _, r := range rs {
		b.Write(diffs.Encode(r.Pushed()))
	}
	b.WriteString("\n")
	return b.String()
}

// minQuote is the length, in characters, from which a changed line found in
// an answer counts as quoted.
const minQuote = 20

// quoted returns the problems of an answer that quotes the records rs: a
// trimmed changed line of minQuote characters or more, or a file path with a
// folder or an extension, standing on its own, in a line old doesn't have.
func quoted(answer, old []byte, rs []diffs.Record) []string {
	text := added(answer, old)
	var problems []string
	add := func(p string) {
		if !slices.Contains(problems, p) {
			problems = append(problems, p)
		}
	}
	for _, r := range rs {
		for _, f := range r.Files {
			for _, h := range f.Hunks {
				if !strings.HasPrefix(h, "+") && !strings.HasPrefix(h, "-") {
					continue
				}
				line := strings.TrimSpace(h[1:])
				if utf8.RuneCountInString(line) >= minQuote && strings.Contains(text, line) {
					add(fmt.Sprintf("quotes a changed line: %q", line))
				}
			}
		}
	}
	for _, r := range rs {
		for _, f := range r.Files {
			if strings.ContainsAny(f.Path, "/.") && standsAlone(text, f.Path) {
				add(fmt.Sprintf("names a file path: %q", f.Path))
			}
		}
	}
	return problems
}

// added returns the lines of answer that old doesn't have word for word.
func added(answer, old []byte) string {
	kept := lineSet(old)
	var out []string
	for _, line := range lines(answer) {
		if !kept[normalize(line)] {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// standsAlone reports whether text holds word with no path character
// right before it and none but a full stop right after it.
func standsAlone(text, word string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], word)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(word)
		before := start == 0 || !pathChar(text[start-1])
		after := end == len(text) || !pathChar(text[end]) || text[end] == '.' && (end+1 == len(text) || !pathChar(text[end+1]))
		if before && after {
			return true
		}
		i = start + 1
	}
}

// pathChar reports whether c can be part of a path.
func pathChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_./-", c) >= 0
}
