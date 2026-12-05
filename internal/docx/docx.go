package docx

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

var parser = goldmark.New(goldmark.WithExtensions(extension.Table)).Parser()

// Convert returns the .docx package for the Markdown document md.
func Convert(md []byte) ([]byte, error) {
	root := parser.Parse(text.NewReader(md))
	w := &writer{src: md}
	w.document(root)
	return pack(w)
}
