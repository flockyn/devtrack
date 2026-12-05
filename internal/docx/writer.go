package docx

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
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
}

func (w *writer) document(root ast.Node) {
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		w.block(n)
	}
}

func (w *writer) block(n ast.Node) {
	style := ""
	if h, ok := n.(*ast.Heading); ok {
		style = "Heading" + strconv.Itoa(h.Level)
	}
	w.paragraph(n, style)
}

// paragraph writes the inlines of n as one paragraph in the given style.
func (w *writer) paragraph(n ast.Node, style string) {
	w.body.WriteString("<w:p>")
	if style != "" {
		w.body.WriteString(`<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`)
	}
	w.inlines(n)
	w.flush()
	w.body.WriteString("</w:p>\n")
}

func (w *writer) inlines(parent ast.Node) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		if t, ok := n.(*ast.Text); ok {
			w.text.Write(t.Segment.Value(w.src))
			if t.SoftLineBreak() {
				w.text.WriteByte(' ')
			}
		}
	}
}

// flush writes the collected text as one run.
func (w *writer) flush() {
	if w.text.Len() == 0 {
		return
	}
	w.body.WriteString(`<w:r><w:t xml:space="preserve">`)
	escape(&w.body, w.text.String())
	w.body.WriteString("</w:t></w:r>")
	w.text.Reset()
}

func (w *writer) documentXML() string {
	return docOpen + w.body.String() + docClose
}

func (w *writer) relsXML() string {
	return xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering" Target="numbering.xml"/>
</Relationships>
`
}

func escape(b *strings.Builder, s string) {
	_ = xml.EscapeText(b, []byte(s))
}
