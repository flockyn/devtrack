package docx

import (
	"strconv"

	extast "github.com/yuin/goldmark/extension/ast"
)

// textWidth is the width in twentieths of a point that tables span: an A4
// page less one-inch margins, so tables fit on Letter pages too.
const textWidth = 9026

// table writes a GFM table, its columns sharing the text width evenly and
// its header row in bold, repeated on each page.
func (w *writer) table(t *extast.Table) {
	col := strconv.Itoa(textWidth / len(t.Alignments))
	w.body.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="Table"/><w:tblW w:w="` + strconv.Itoa(textWidth) +
		`" w:type="dxa"/></w:tblPr><w:tblGrid>`)
	for range t.Alignments {
		w.body.WriteString(`<w:gridCol w:w="` + col + `"/>`)
	}
	w.body.WriteString("</w:tblGrid>\n")
	for row := t.FirstChild(); row != nil; row = row.NextSibling() {
		_, header := row.(*extast.TableHeader)
		w.body.WriteString("<w:tr>")
		if header {
			w.body.WriteString("<w:trPr><w:tblHeader/></w:trPr>")
		}
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			w.body.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + col + `" w:type="dxa"/></w:tcPr><w:p>`)
			if align := cell.(*extast.TableCell).Alignment; align != extast.AlignNone {
				w.body.WriteString(`<w:pPr><w:jc w:val="` + align.String() + `"/></w:pPr>`)
			}
			w.inlines(cell, format{bold: header})
			w.flush()
			w.body.WriteString("</w:p></w:tc>")
		}
		w.body.WriteString("</w:tr>\n")
	}
	w.body.WriteString("</w:tbl>\n")
}
