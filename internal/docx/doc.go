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
//	                               Hyperlink, Table and the report's Title,
//	                               Subtitle, SectionLabel, ItemTitle,
//	                               ItemMeta and ItemText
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
// A document that starts with the title of a built-in report format, "#
// Weekly Activity Log - W50 (Dec_07 - Dec_11)" or "# Daily Activity Log -
// Monday, 2026-12-07 (W50)", is laid out as a report: a Title and Subtitle
// block ("Weekly report · W50" and "Dec 07 – Dec 11", or "Daily report" and
// the date), each day as a Heading2 such as "Monday, Dec 07", leaving out the
// days with nothing under them, the Done, Blockers and Next labels in the
// SectionLabel style, and each Done item, "- **title** · meta", as its title
// in ItemTitle, its meta in the small grey ItemMeta and the lines below it in
// ItemText. Everything else, a day of the earlier layout included, converts
// as above.
//
// Each paragraph and table row sits on its own line of document.xml, so the
// golden files under test/fixtures/docx diff line by line.
package docx
