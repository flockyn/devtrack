package report

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// ErrNoHeading is returned when a rendered section does not start with a
// heading.
var ErrNoHeading = errors.New("report: section has no heading")

// heading is a top-level Markdown heading and the byte offset of its line.
type heading struct {
	level int
	text  string
	start int
}

// headings lists the document's top-level headings in order. Parsing with
// goldmark skips "#" lines inside fenced code, HTML blocks and lists.
func headings(doc []byte) []heading {
	root := goldmark.DefaultParser().Parse(text.NewReader(doc))
	var out []heading
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok {
			continue
		}
		start, ok := headingStart(doc, h)
		if !ok {
			continue
		}
		out = append(out, heading{level: h.Level, text: headingText(doc, h), start: start})
	}
	return out
}

// headingStart returns the offset of the first byte of the heading's line.
func headingStart(doc []byte, h *ast.Heading) (int, bool) {
	pos := h.Pos()
	if pos < 0 {
		if h.Lines().Len() == 0 {
			return 0, false
		}
		pos = h.Lines().At(0).Start
	}
	return bytes.LastIndexByte(doc[:pos], '\n') + 1, true
}

func headingText(doc []byte, h *ast.Heading) string {
	var b strings.Builder
	lines := h.Lines()
	for i := range lines.Len() {
		if i > 0 {
			b.WriteByte(' ')
		}
		seg := lines.At(i)
		b.Write(bytes.TrimSpace(seg.Value(doc)))
	}
	return strings.TrimSpace(b.String())
}

// ReplaceSection puts section into doc, replacing the top-level section with
// the same heading or inserting it in date order within date's week. It
// returns ErrNoHeading when section does not start with a heading.
func ReplaceSection(doc, section []byte, date time.Time) ([]byte, error) {
	own := headings(section)
	if len(own) == 0 || own[0].start != 0 {
		return nil, ErrNoHeading
	}
	target := own[0]
	body := bytes.TrimRight(section, "\r\n")
	p := parsed{doc: doc, all: headings(doc)}

	if s, ok := p.find(target); ok {
		return splice(doc, body, s), nil
	}
	at := p.insertAt(target.level, date)
	return splice(doc, body, span{at, at}), nil
}

// parsed is a document and its top-level headings.
type parsed struct {
	doc []byte
	all []heading
}

// span is a byte range [start, end) of a document.
type span struct {
	start, end int
}

// find returns the span of the section whose heading matches target.
func (p parsed) find(target heading) (span, bool) {
	for i, h := range p.all {
		if h.level == target.level && h.text == target.text {
			return span{h.start, p.sectionEnd(i, h.level)}, true
		}
	}
	return span{}, false
}

// sectionEnd returns where the section of the i-th heading, of the given
// level, ends: at the next heading of the same or a higher level, or at the
// end of the document.
func (p parsed) sectionEnd(i, level int) int {
	for _, h := range p.all[i+1:] {
		if h.level <= level {
			return h.start
		}
	}
	return len(p.doc)
}

// insertAt finds where a missing day section goes: before the first heading
// of a later day of the same ISO week, or after the last earlier day's
// section, or at the end when the document has no day headings.
func (p parsed) insertAt(level int, date time.Time) int {
	days := weekHeadings(date)
	day := startOfDay(date)
	at := len(p.doc)
	for i, h := range p.all {
		d, ok := days[h.text]
		if h.level != level || !ok {
			continue
		}
		if d.After(day) {
			return h.start
		}
		at = p.sectionEnd(i, level)
	}
	return at
}

// weekHeadings maps the day heading of each day of date's ISO week to its date.
func weekHeadings(date time.Time) map[string]time.Time {
	w := WeekOf(date)
	out := make(map[string]time.Time, 7)
	for i := range 7 {
		d := w.Day(i)
		out[DayHeading(d)] = d
	}
	return out
}

// splice replaces the span of doc with body, keeping one blank line between
// the section and the text around it.
func splice(doc, body []byte, s span) []byte {
	before, after := doc[:s.start], doc[s.end:]
	var out bytes.Buffer
	out.Grow(len(doc) + len(body) + 4)
	out.Write(before)
	if len(before) > 0 {
		if !bytes.HasSuffix(before, []byte("\n")) {
			out.WriteByte('\n')
		}
		if !bytes.HasSuffix(before, []byte("\n\n")) && !bytes.HasSuffix(before, []byte("\n\r\n")) {
			out.WriteByte('\n')
		}
	}
	out.Write(body)
	out.WriteByte('\n')
	if len(after) > 0 {
		out.WriteByte('\n')
		out.Write(after)
	}
	return out.Bytes()
}

// Apply renders the day's section and puts it into doc, rendering a new file
// first when doc is nil.
func (f *Format) Apply(doc []byte, day Day) ([]byte, error) {
	if doc == nil {
		var err error
		if doc, err = f.RenderFile(day.Date); err != nil {
			return nil, err
		}
	}
	section, err := f.RenderDay(day)
	if err != nil {
		return nil, err
	}
	return ReplaceSection(doc, section, day.Date)
}

// UpdateFile applies the day's section to the report file at path, creating
// the file and its directories from the file template when it is missing.
func (f *Format) UpdateFile(path string, day Day) error {
	doc, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		doc = nil
	case err != nil:
		return fmt.Errorf("report: read %s: %w", path, err)
	}
	out, err := f.Apply(doc, day)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("report: create directory for %s: %w", path, err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return fmt.Errorf("report: write %s: %w", path, err)
	}
	return nil
}

// findSection returns the top-level section of doc that has the same heading
// as section, or nil when doc has none.
func findSection(doc, section []byte) []byte {
	own := headings(section)
	if len(own) == 0 || own[0].start != 0 {
		return nil
	}
	if s, ok := (parsed{doc: doc, all: headings(doc)}).find(own[0]); ok {
		return doc[s.start:s.end]
	}
	return nil
}
