package docx

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// The titles devtrack's built-in formats give a report file and a day.
var (
	weeklyTitle = regexp.MustCompile(`^Weekly Activity Log - W(\d+) \((\w{3})_(\d{2}) - (\w{3})_(\d{2})\)$`)
	dailyTitle  = regexp.MustCompile(`^Daily Activity Log - (\w+, \d{4}-\d{2}-\d{2}) \(W\d+\)$`)
	dayTitle    = regexp.MustCompile(`^(\w+) - (\w{3})_(\d{2})$`)
)

// The section labels of a day in the stand-up layout.
var sectionLabels = map[string]bool{"✅ Done": true, "🚧 Blockers": true, "➡️ Next": true}

// isReport reports whether the document starts with the title of a built-in
// report format.
func isReport(root ast.Node, src []byte) bool {
	h, ok := root.FirstChild().(*ast.Heading)
	if !ok || h.Level != 1 {
		return false
	}
	title := plainText(h, src)
	return weeklyTitle.MatchString(title) || dailyTitle.MatchString(title)
}

// reportBlock writes n in the report's document layout and reports whether
// it did: the title block, the day headings without the empty days, the
// section labels and the Done items.
func (w *writer) reportBlock(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.Heading:
		title := plainText(n, w.src)
		if m := weeklyTitle.FindStringSubmatch(title); m != nil && n.Level == 1 {
			w.styled("Title", "Weekly report · W"+m[1])
			w.styled("Subtitle", m[2]+" "+m[3]+" – "+m[4]+" "+m[5])
			return true
		}
		if m := dailyTitle.FindStringSubmatch(title); m != nil && n.Level == 1 {
			w.styled("Title", "Daily report")
			w.styled("Subtitle", m[1])
			return true
		}
		if m := dayTitle.FindStringSubmatch(title); m != nil && n.Level == 2 {
			if next, ok := n.NextSibling().(*ast.Heading); n.NextSibling() == nil || ok && next.Level <= 2 {
				return true
			}
			w.styled("Heading2", m[1]+", "+m[2]+" "+m[3])
			return true
		}
	case *ast.Paragraph:
		if label := labelText(n, w.src); sectionLabels[label] {
			w.styled("SectionLabel", label)
			return true
		}
	case *ast.List:
		w.reportList(n)
		return true
	}
	return false
}

// reportList writes each Done item of l as its title, its meta line and the
// lines below it, and any other item as a bullet.
func (w *writer) reportList(l *ast.List) {
	pPr := w.numbering(l, 0)
	for item := l.FirstChild(); item != nil; item = item.NextSibling() {
		first := item.FirstChild()
		strong, ok := doneTitle(first, w.src)
		if !ok {
			w.item(item, pPr, 0)
			continue
		}
		w.para(`<w:pStyle w:val="ItemTitle"/>`, func() { w.inlines(strong, format{}) })
		w.body.WriteByte('\n')
		w.para(`<w:pStyle w:val="ItemMeta"/>`, func() { w.meta(strong) })
		w.body.WriteByte('\n')
		for c := first.NextSibling(); c != nil; c = c.NextSibling() {
			sub, ok := c.(*ast.List)
			if !ok {
				w.block(c)
				continue
			}
			for line := sub.FirstChild(); line != nil; line = line.NextSibling() {
				for b := line.FirstChild(); b != nil; b = b.NextSibling() {
					if b == line.FirstChild() && (b.Kind() == ast.KindTextBlock || b.Kind() == ast.KindParagraph) {
						w.paragraph(b, `<w:pStyle w:val="ItemText"/>`)
					} else {
						w.block(b)
					}
				}
			}
		}
	}
}

// meta writes the inlines after a Done item's bold title, without the
// " · " that starts them.
func (w *writer) meta(strong ast.Node) {
	for n := strong.NextSibling(); n != nil; n = n.NextSibling() {
		if t, ok := n.(*ast.Text); ok && n == strong.NextSibling() {
			v := strings.TrimPrefix(string(t.Segment.Value(w.src)), " · ")
			w.write([]byte(v), format{})
			continue
		}
		w.inline(n, format{})
	}
}

// doneTitle returns the bold title of a Done item's first block,
// "**title** · meta", and whether it is one.
func doneTitle(first ast.Node, src []byte) (ast.Node, bool) {
	if first == nil || first.Kind() != ast.KindTextBlock && first.Kind() != ast.KindParagraph {
		return nil, false
	}
	strong, ok := first.FirstChild().(*ast.Emphasis)
	if !ok || strong.Level != 2 {
		return nil, false
	}
	t, ok := strong.NextSibling().(*ast.Text)
	return strong, ok && strings.HasPrefix(string(t.Segment.Value(src)), " · ")
}

// labelText returns the text of a paragraph that is only bold text, or "".
func labelText(p *ast.Paragraph, src []byte) string {
	strong, ok := p.FirstChild().(*ast.Emphasis)
	if !ok || strong.Level != 2 || strong.NextSibling() != nil {
		return ""
	}
	return plainText(strong, src)
}

// styled writes a paragraph of the style with plain text s.
func (w *writer) styled(style, s string) {
	w.para(`<w:pStyle w:val="`+style+`"/>`, func() { w.write([]byte(s), format{}) })
	w.body.WriteByte('\n')
}

// plainText returns the text of n's inlines.
func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := c.(*ast.Text); ok && entering {
			b.Write(t.Segment.Value(src))
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}
