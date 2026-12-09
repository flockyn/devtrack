package tui

import (
	"slices"
	"strings"
)

// splitLines is s split into lines, without the newline that ends the last;
// none for "".
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// screen is a view's parts: head on top, foot on the last lines, and body
// then dock between them.
type screen struct{ head, body, dock, foot string }

// frame is s padded or cut (body, dock, then head) to the terminal's height
// and width, dock right above foot; before the height is known, the parts
// one after the other.
func (m Model) frame(s screen) string {
	h, b, d, f := splitLines(s.head), splitLines(s.body), splitLines(s.dock), splitLines(s.foot)
	var all []string
	if m.height <= 0 {
		all = slices.Concat(h, b, d, f)
	} else {
		f = f[max(0, len(f)-m.height):]
		h = h[:min(len(h), m.height-len(f))]
		left := m.height - len(h) - len(f)
		d = d[:min(len(d), left)]
		left -= len(d)
		b = b[:min(len(b), left)]
		all = slices.Concat(h, b, make([]string, left-len(b)), d, f)
	}
	for i, l := range all {
		all[i] = cut(l, m.width())
	}
	return strings.Join(all, "\n")
}

// room is how many lines the body has between head, dock and foot; 0, no
// limit, before the height is known.
func (m Model) room(head, dock, foot string) int {
	if m.height <= 0 {
		return 0
	}
	return max(0, m.height-len(splitLines(head))-len(splitLines(dock))-len(splitLines(foot)))
}

// padTo is lines with blank ones added to make n.
func padTo(lines []string, n int) []string {
	return append(lines, make([]string, max(0, n-len(lines)))...)
}

// scrollLines is the text that fits room from top, with markers of the
// lines hidden above and below, and that top, kept within the last page.
// A room of 0 shows all.
func (m Model) scrollLines(text []string, top, room int) ([]string, int) {
	n := len(text)
	if room <= 0 || n <= room {
		return text, 0
	}
	last := n - room
	if room >= 3 {
		last++ // the last page has the line above, not the one below
	}
	top = max(0, min(top, last))
	return m.scrolled(pane{lines: text, sel: top, top: top}, room)
}
