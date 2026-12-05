package docx

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"io"
)

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// Parts that are the same in every package.
var (
	//go:embed parts/content_types.xml
	contentTypes string
	//go:embed parts/rels.xml
	packageRels string
	//go:embed parts/styles.xml
	styles string
)

// pack zips the parts of a .docx package around the body w wrote.
func pack(w *writer) ([]byte, error) {
	parts := []struct{ name, data string }{
		{"[Content_Types].xml", contentTypes},
		{"_rels/.rels", packageRels},
		{"word/document.xml", w.documentXML()},
		{"word/_rels/document.xml.rels", w.relsXML()},
		{"word/styles.xml", styles},
		{"word/numbering.xml", w.numberingXML()},
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, p := range parts {
		f, err := z.Create(p.name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(f, p.data); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
