package docx

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// Convert returns the .docx package for the Markdown document md.
func Convert(md []byte) ([]byte, error) {
	root := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser().Parse(text.NewReader(md))
	w := &writer{src: md}
	w.document(root)
	return pack(w)
}
