package output

import (
	"context"
	"time"
)

// Report is the day's report file; Path is empty when the run made none.
type Report struct {
	Day     time.Time
	Path    string // slash-separated, relative to the log repo
	Content []byte
	Section []byte // the day's section of Content
}

// Output receives the daily report.
type Output interface {
	// Publish sends or stores the report.
	Publish(ctx context.Context, r Report) error
}
