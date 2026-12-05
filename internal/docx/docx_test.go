package docx

import (
	"archive/zip"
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
var goldens = []string{"paragraphs", "headings", "inline", "links", "lists", "code", "table", "fallback", "report"}

func TestConvertGolden(t *testing.T) {
	for _, name := range goldens {
		t.Run(name, func(t *testing.T) {
			got, err := Convert(fixtures.Docx(t, name+".input.md"))
			require.NoError(t, err)
			fixtures.AssertDocx(t, name+".golden.xml", part(t, got, "word/document.xml"))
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
		dec := xml.NewDecoder(bytes.NewReader(part(t, got, name)))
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
		styles := string(part(t, got, "word/styles.xml"))
		for _, m := range re.FindAllStringSubmatch(string(part(t, got, "word/document.xml")), -1) {
			assert.Contains(t, styles, `w:styleId="`+m[1]+`"`, name)
		}
	}
}

func TestConvertLinksAreExternalRelationships(t *testing.T) {
	got, err := Convert(fixtures.Docx(t, "links.input.md"))
	require.NoError(t, err)
	rels := string(part(t, got, "word/_rels/document.xml.rels"))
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
	numbering := string(part(t, got, "word/numbering.xml"))
	assert.Contains(t, numbering, `<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>`)
	assert.Contains(t, numbering, `<w:num w:numId="2"><w:abstractNumId w:val="1"/>`+
		`<w:lvlOverride w:ilvl="1"><w:startOverride w:val="1"/></w:lvlOverride></w:num>`)
	assert.Contains(t, numbering, `<w:num w:numId="3"><w:abstractNumId w:val="1"/>`+
		`<w:lvlOverride w:ilvl="0"><w:startOverride w:val="3"/></w:lvlOverride></w:num>`)
}

// part returns the named file of the .docx package b.
func part(t *testing.T, b []byte, name string) []byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	require.NoError(t, err)
	f, err := r.Open(name)
	require.NoError(t, err, name)
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	require.NoError(t, err)
	return data
}
