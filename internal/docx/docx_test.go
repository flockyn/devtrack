package docx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// goldens names the fixture pairs under test/fixtures/docx.
var goldens = []string{"paragraphs", "headings", "inline", "links", "lists", "code", "table", "fallback", "report", "standup"}

func TestConvertGolden(t *testing.T) {
	for _, name := range goldens {
		t.Run(name, func(t *testing.T) {
			got, err := Convert(fixtures.Docx(t, name+".input.md"))
			require.NoError(t, err)
			fixtures.AssertDocx(t, name+".golden.xml", fixtures.DocxPart(t, got, "word/document.xml"))
		})
	}
}

func TestConvertWritesWellFormedParts(t *testing.T) {
	got, err := Convert([]byte("# Title\n\nText.\n"))
	require.NoError(t, err)
	for _, name := range []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"word/document.xml",
		"word/_rels/document.xml.rels",
		"word/styles.xml",
		"word/numbering.xml",
	} {
		dec := xml.NewDecoder(bytes.NewReader(fixtures.DocxPart(t, got, name)))
		for {
			_, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			require.NoError(t, err, name)
		}
	}
}

func TestConvertDefinesEveryStyleItUses(t *testing.T) {
	re := regexp.MustCompile(`<w:(?:p|r|tbl)Style w:val="([^"]+)"/>`)
	for _, name := range goldens {
		got, err := Convert(fixtures.Docx(t, name+".input.md"))
		require.NoError(t, err)
		styles := string(fixtures.DocxPart(t, got, "word/styles.xml"))
		for _, m := range re.FindAllStringSubmatch(string(fixtures.DocxPart(t, got, "word/document.xml")), -1) {
			assert.Contains(t, styles, `w:styleId="`+m[1]+`"`, name)
		}
	}
}

func TestConvertLinksAreExternalRelationships(t *testing.T) {
	got, err := Convert(fixtures.Docx(t, "links.input.md"))
	require.NoError(t, err)
	rels := string(fixtures.DocxPart(t, got, "word/_rels/document.xml.rels"))
	const hyperlink = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"`
	for id, target := range map[string]string{
		"rId3": "https://git.example.com/acme/payment-service/-/merge_requests/104",
		"rId4": "https://example.com/a?b=1&amp;c=2",
		"rId5": "https://example.com/auto",
	} {
		assert.Contains(t, rels, `<Relationship Id="`+id+`" `+hyperlink+` Target="`+target+`" TargetMode="External"/>`)
	}
}

func TestConvertNumbersEachOrderedListFromItsStart(t *testing.T) {
	got, err := Convert(fixtures.Docx(t, "lists.input.md"))
	require.NoError(t, err)
	numbering := string(fixtures.DocxPart(t, got, "word/numbering.xml"))
	assert.Contains(t, numbering, `<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>`)
	assert.Contains(t, numbering, `<w:num w:numId="2"><w:abstractNumId w:val="1"/>`+
		`<w:lvlOverride w:ilvl="1"><w:startOverride w:val="1"/></w:lvlOverride></w:num>`)
	assert.Contains(t, numbering, `<w:num w:numId="3"><w:abstractNumId w:val="1"/>`+
		`<w:lvlOverride w:ilvl="0"><w:startOverride w:val="3"/></w:lvlOverride></w:num>`)
}

// paragraph returns a paragraph of the style with one plain run of text.
func paragraph(style, text string) string {
	return `<w:p><w:pPr><w:pStyle w:val="` + style + `"/></w:pPr><w:r><w:t xml:space="preserve">` + text + `</w:t></w:r></w:p>`
}

func TestConvertLaysOutAReportAsADocument(t *testing.T) {
	daily := "# Daily Activity Log - Monday, 2026-12-07 (W50)\n\n## Monday - Dec_07\n\n**✅ Done**\n\n- **Sprint planning** · meeting\n"
	for name, tt := range map[string]struct {
		md         string
		want, nope []string
	}{
		"weekly": {
			md: string(fixtures.Docx(t, "standup.input.md")),
			want: []string{
				paragraph("Title", "Weekly report · W50"), paragraph("Subtitle", "Dec 07 – Dec 11"),
				paragraph("Heading2", "Monday, Dec 07"), paragraph("SectionLabel", "✅ Done"),
				paragraph("ItemTitle", "Referral rewards for partners"),
				`<w:p><w:pPr><w:pStyle w:val="ItemMeta"/></w:pPr><w:r><w:t xml:space="preserve">API Gateway · merged · </w:t></w:r>` +
					`<w:hyperlink r:id="rId3"><w:r><w:rPr><w:rStyle w:val="Hyperlink"/></w:rPr><w:t xml:space="preserve">#474</w:t></w:r></w:hyperlink>` +
					`<w:r><w:t xml:space="preserve"> · 09:12–11:40</w:t></w:r></w:p>`,
				paragraph("ItemText", "Added rewards for partners whose referral link brought in a sign-up."),
				paragraph("SectionLabel", "🚧 Blockers"), paragraph("Heading2", "Wednesday, Dec 09"),
			},
			nope: []string{"Thursday", "Friday", "Weekly Activity Log"},
		},
		"daily": {
			md:   daily,
			want: []string{paragraph("Title", "Daily report"), paragraph("Subtitle", "Monday, 2026-12-07")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Convert([]byte(tt.md))
			require.NoError(t, err)
			doc := string(fixtures.DocxPart(t, got, "word/document.xml"))
			for _, want := range tt.want {
				assert.Contains(t, doc, want)
			}
			for _, nope := range tt.nope {
				assert.NotContains(t, doc, nope)
			}
		})
	}
}
