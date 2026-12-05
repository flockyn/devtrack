// Package docx converts Markdown reports into Word documents.
//
// [Convert] parses Markdown with goldmark and its GFM table extension, then
// walks the tree and writes a minimal OOXML package with archive/zip:
//
//	[Content_Types].xml            part content types
//	_rels/.rels                    points at the main document
//	word/document.xml              the body
//	word/_rels/document.xml.rels   styles, numbering and one external
//	                               relationship per hyperlink
//	word/styles.xml                Heading1-6, ListParagraph, Code, CodeChar,
//	                               Hyperlink and Table
//	word/numbering.xml             bullet and decimal lists of nine levels
//
// The parts that never change, content types, package relationships and
// styles, are embedded from parts/.
//
// Headings, paragraphs, bold, italic, inline code, links, nested bullet and
// ordered lists, code blocks and tables map to their Word counterparts. All
// bullets share one numbering instance; each ordered list gets its own, so it
// counts from its own start. Anything else falls back to plain paragraphs:
// block quotes write their contents, HTML is kept as text and images write
// their alt text. No page setup is written, so Word's defaults apply.
//
// Each paragraph and table row sits on its own line of document.xml, so the
// golden files under test/fixtures/docx diff line by line.
package docx
