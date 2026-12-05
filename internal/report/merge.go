package report

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Validate returns the problems of answer, the LLM's merge of the old section
// with the plain section rendered from the day's data, or nil.
func Validate(answer, old, plain []byte) []string {
	var problems []string
	want := headings(plain)
	got := headings(answer)
	if len(want) > 0 && (len(got) == 0 || got[0].start != 0 || got[0].text != want[0].text || got[0].level != want[0].level) {
		problems = append(problems, fmt.Sprintf("the answer must start with the heading %q", firstLine(plain)))
	}
	kept := lineSet(answer)
	for _, line := range handWritten(old, plain) {
		if !kept[normalize(line)] {
			problems = append(problems, fmt.Sprintf("hand-written line missing: %q", line))
		}
	}
	have := urlSet(answer)
	for _, u := range urls(plain) {
		if !have[u] {
			problems = append(problems, "link from the data missing: "+u)
		}
	}
	known := urlSet(append(slices.Clone(plain), old...))
	for _, u := range urls(answer) {
		if !known[u] {
			problems = append(problems, "unknown URL: "+u)
		}
	}
	return problems
}

// handWritten returns the lines of the old section below its heading that
// did not come from the data: not blank, not a line of the plain section and
// not holding one of its URLs.
func handWritten(old, plain []byte) []string {
	data := lineSet(plain)
	urls := urlSet(plain)
	var out []string
	for i, line := range lines(old) {
		if i == 0 || normalize(line) == "" || data[normalize(line)] || hasAny(line, urls) {
			continue
		}
		out = append(out, line)
	}
	return out
}

// urlPattern matches a bare or Markdown-linked http(s) URL.
var urlPattern = regexp.MustCompile(`https?://[^\s<>()\[\]]+`)

// urls returns the distinct URLs in b in order.
func urls(b []byte) []string {
	var out []string
	for _, u := range urlPattern.FindAllString(string(b), -1) {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

func urlSet(b []byte) map[string]bool {
	set := map[string]bool{}
	for _, u := range urls(b) {
		set[u] = true
	}
	return set
}

func hasAny(line string, urls map[string]bool) bool {
	for _, u := range urlPattern.FindAllString(line, -1) {
		if urls[u] {
			return true
		}
	}
	return false
}

func lines(b []byte) []string {
	return strings.Split(strings.ReplaceAll(strings.TrimRight(string(b), "\r\n"), "\r\n", "\n"), "\n")
}

// lineSet returns the normalized lines of b.
func lineSet(b []byte) map[string]bool {
	set := map[string]bool{}
	for _, line := range lines(b) {
		set[normalize(line)] = true
	}
	return set
}

// normalize drops a line's list marker and collapses its spaces, so moving a
// line to another level does not change it.
func normalize(line string) string {
	fields := strings.Fields(line)
	if len(fields) > 0 && (fields[0] == "-" || fields[0] == "*" || fields[0] == "+") {
		fields = fields[1:]
	}
	return strings.Join(fields, " ")
}

func firstLine(b []byte) string {
	line, _, _ := bytes.Cut(b, []byte("\n"))
	return string(bytes.TrimRight(line, "\r"))
}
