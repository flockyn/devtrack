package docx

import (
	"fmt"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// ordered is the numbering instance of one ordered list: the level it sits
// at and the number it starts from.
type ordered struct {
	level, start int
}

// list writes the items of l at the given nesting level. Bullets share
// numbering instance 1; each ordered list gets its own, so it starts afresh.
func (w *writer) list(l *ast.List, level int) {
	pPr := w.numbering(l, level)
	for item := l.FirstChild(); item != nil; item = item.NextSibling() {
		w.item(item, pPr, level)
	}
}

// numbering returns the paragraph properties of the items of l at level,
// giving an ordered list its own numbering instance.
func (w *writer) numbering(l *ast.List, level int) string {
	numID := 1
	if l.IsOrdered() {
		numID = firstOrderedNumID + len(w.nums)
		w.nums = append(w.nums, ordered{level, l.Start})
	}
	return fmt.Sprintf(`<w:pStyle w:val="ListParagraph"/><w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, level, numID)
}

// item writes a list item at level with the paragraph properties pPr, and
// the lists inside it one level deeper.
func (w *writer) item(item ast.Node, pPr string, level int) {
	for c := item.FirstChild(); c != nil; c = c.NextSibling() {
		switch {
		case c.Kind() == ast.KindList:
			w.list(c.(*ast.List), level+1)
		case c == item.FirstChild() && (c.Kind() == ast.KindTextBlock || c.Kind() == ast.KindParagraph):
			w.paragraph(c, pPr)
		default:
			w.block(c)
		}
	}
}

// numberingXML returns word/numbering.xml: abstract bullet and decimal
// lists of nine levels, then the instances that list wrote.
func (w *writer) numberingXML() string {
	var b strings.Builder
	b.WriteString(xmlHeader + `<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` + "\n")
	bullets := []string{"•", "◦", "▪"}
	for id, format := range []string{"bullet", "decimal"} {
		fmt.Fprintf(&b, `<w:abstractNum w:abstractNumId="%d"><w:multiLevelType w:val="hybridMultilevel"/>`, id)
		for lvl := range 9 {
			text := bullets[lvl%len(bullets)]
			if format == "decimal" {
				text = fmt.Sprintf("%%%d.", lvl+1)
			}
			fmt.Fprintf(&b, `<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="%s"/><w:lvlText w:val="%s"/>`+
				`<w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr></w:lvl>`,
				lvl, format, text, 720*(lvl+1))
		}
		b.WriteString("</w:abstractNum>\n")
	}
	b.WriteString(`<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>` + "\n")
	for i, o := range w.nums {
		fmt.Fprintf(&b, `<w:num w:numId="%d"><w:abstractNumId w:val="1"/>`+
			`<w:lvlOverride w:ilvl="%d"><w:startOverride w:val="%d"/></w:lvlOverride></w:num>`+"\n", firstOrderedNumID+i, o.level, o.start)
	}
	b.WriteString("</w:numbering>\n")
	return b.String()
}
