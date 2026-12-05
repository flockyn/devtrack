package output

import "context"

// Archive is a year's archive zip.
type Archive struct {
	Year    int
	Path    string // slash-separated, relative to the log repo
	Content []byte
	Files   int // how many files it holds
}

// Archiver is an output that can receive a year's archive.
type Archiver interface {
	// Archive sends or stores the zip.
	Archive(ctx context.Context, a Archive) error
}
