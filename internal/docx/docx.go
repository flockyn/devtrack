package docx

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/text"
)

// Convert returns the .docx package for the Markdown document md.
func Convert(md []byte) ([]byte, error) {
	root := goldmark.DefaultParser().Parse(text.NewReader(md))
	w := &writer{src: md}
	w.document(root)
	return pack(w)
}
