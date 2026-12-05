package docx

import (
	"bytes"
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

const docOpen = xmlHeader + `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"` +
	` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<w:body>
`

const docClose = `</w:body>
</w:document>
`

// writer turns a goldmark tree into WordprocessingML body elements.
type writer struct {
	src  []byte
	body strings.Builder
	text strings.Builder // text of the run being collected
	cur  format          // format of that run
	urls []string        // hyperlink targets, as relationships rId3 on
	nums []ordered       // ordered lists, as numbering instances 2 on
}

// format is the character formatting of a run.
type format struct {
	bold, italic, code, link bool
}

func (f format) linked() format {
	f.link = true
	return f
}

func (w *writer) document(root ast.Node) {
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		w.block(n)
	}
}

func (w *writer) block(n ast.Node) {
	switch n := n.(type) {
	case *ast.Heading:
		w.paragraph(n, `<w:pStyle w:val="Heading`+strconv.Itoa(n.Level)+`"/>`)
	case *ast.List:
		w.list(n, 0)
	case *extast.Table:
		w.table(n)
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		w.lines(n, `<w:pStyle w:val="Code"/>`)
	case *ast.HTMLBlock:
		w.lines(n, "")
	default:
		if c := n.FirstChild(); c != nil && c.Type() == ast.TypeBlock {
			for ; c != nil; c = c.NextSibling() {
				w.block(c)
			}
			return
		}
		w.paragraph(n, "")
	}
}

// lines writes each source line of n as plain text in a paragraph of its own
// with the paragraph properties pPr.
func (w *writer) lines(n ast.Node, pPr string) {
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		line := seg.Value(w.src)
		w.body.WriteString("<w:p>")
		if pPr != "" {
			w.body.WriteString("<w:pPr>" + pPr + "</w:pPr>")
		}
		w.write(bytes.TrimRight(line, "\r\n"), format{})
		w.flush()
		w.body.WriteString("</w:p>\n")
	}
}

// paragraph writes the inlines of n as one paragraph with the paragraph
// properties pPr, given as the element's inner XML.
func (w *writer) paragraph(n ast.Node, pPr string) {
	w.body.WriteString("<w:p>")
	if pPr != "" {
		w.body.WriteString("<w:pPr>" + pPr + "</w:pPr>")
	}
	w.inlines(n)
	w.flush()
	w.body.WriteString("</w:p>\n")
}

func (w *writer) inlines(parent ast.Node) {
	w.inlinesAs(parent, format{})
}

func (w *writer) inlinesAs(parent ast.Node, f format) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		w.inline(n, f)
	}
}

// inline writes the inline node n in format f. Nodes without a Word
// counterpart, such as images, write the text they contain.
func (w *writer) inline(n ast.Node, f format) {
	switch n := n.(type) {
	case *ast.Text:
		w.plain(n, f)
	case *ast.Emphasis:
		inner := f
		if n.Level == 2 {
			inner.bold = true
		} else {
			inner.italic = true
		}
		w.inlinesAs(n, inner)
	case *ast.Link:
		w.hyperlink(string(n.Destination), func() { w.inlinesAs(n, f.linked()) })
	case *ast.AutoLink:
		w.hyperlink(string(n.URL(w.src)), func() { w.write(n.Label(w.src), f.linked()) })
	case *ast.CodeSpan:
		inner := f
		inner.code = true
		w.inlinesAs(n, inner)
	case *ast.RawHTML:
		for i := range n.Segments.Len() {
			seg := n.Segments.At(i)
			w.write(seg.Value(w.src), f)
		}
	default:
		w.inlinesAs(n, f)
	}
}

// plain writes t with backslash escapes and character references resolved,
// unless it is raw, and a line break inside a paragraph as a space.
func (w *writer) plain(t *ast.Text, f format) {
	v := t.Segment.Value(w.src)
	if !t.IsRaw() {
		v = util.UnescapePunctuations(util.ResolveNumericReferences(util.ResolveEntityNames(v)))
	}
	w.write(v, f)
	if t.SoftLineBreak() || t.HardLineBreak() {
		w.write([]byte(" "), f)
	}
}

// hyperlink wraps the runs that content writes in a hyperlink to url.
func (w *writer) hyperlink(url string, content func()) {
	w.flush()
	w.urls = append(w.urls, url)
	w.body.WriteString(`<w:hyperlink r:id="rId` + strconv.Itoa(len(w.urls)+2) + `">`)
	content()
	w.flush()
	w.body.WriteString("</w:hyperlink>")
}

// write adds text in format f to the run being collected, starting a new run
// when the format changes.
func (w *writer) write(text []byte, f format) {
	if f != w.cur {
		w.flush()
		w.cur = f
	}
	w.text.Write(text)
}

// flush writes the collected text as one run.
func (w *writer) flush() {
	if w.text.Len() == 0 {
		return
	}
	w.body.WriteString("<w:r>")
	if w.cur != (format{}) {
		w.body.WriteString("<w:rPr>")
		switch {
		case w.cur.code:
			w.body.WriteString(`<w:rStyle w:val="CodeChar"/>`)
		case w.cur.link:
			w.body.WriteString(`<w:rStyle w:val="Hyperlink"/>`)
		}
		if w.cur.bold {
			w.body.WriteString("<w:b/>")
		}
		if w.cur.italic {
			w.body.WriteString("<w:i/>")
		}
		w.body.WriteString("</w:rPr>")
	}
	for i, part := range strings.Split(w.text.String(), "\t") {
		if i > 0 {
			w.body.WriteString("<w:tab/>")
		}
		if part != "" {
			w.body.WriteString(`<w:t xml:space="preserve">`)
			escape(&w.body, part)
			w.body.WriteString("</w:t>")
		}
	}
	w.body.WriteString("</w:r>")
	w.text.Reset()
}

func (w *writer) documentXML() string {
	return docOpen + w.body.String() + docClose
}

func (w *writer) relsXML() string {
	var b strings.Builder
	b.WriteString(xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering" Target="numbering.xml"/>
`)
	for i, url := range w.urls {
		b.WriteString(`<Relationship Id="rId` + strconv.Itoa(i+3) +
			`" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="`)
		escape(&b, url)
		b.WriteString(`" TargetMode="External"/>` + "\n")
	}
	b.WriteString("</Relationships>\n")
	return b.String()
}

func escape(b *strings.Builder, s string) {
	_ = xml.EscapeText(b, []byte(s))
}
