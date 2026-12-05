package pipeline

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/store"
)

// Reporter merges a day into its report file in the log repo.
type Reporter struct {
	Merger   report.Merger
	Dir      string // the log repo
	Filename string // the report.filename pattern
}

// Summary is a day merged into its report file.
type Summary struct {
	report.Merged
	Path          string // the report file, slash-separated and relative to the log repo
	Doc           []byte // the whole file with the merged section
	GeneratedPath string // where the log repo keeps the day's Generated lines, like Path
}

// GeneratedPath returns where the log repo keeps the lines that the last
// merge of the day generated: events/YYYY/MM/DD.generated.md.
func GeneratedPath(day time.Time) string {
	return path.Join(store.EventsDir, day.Format("2006/01/02")+".generated.md")
}

// Settings returns the files that let another machine make the same report.
func (r Reporter) Settings() (map[string][]byte, error) {
	return r.Merger.Settings(r.Filename)
}

// Merge merges day into its section of the report file, starting the file
// from the format's template when it does not exist yet, and replaces the
// lines that the day's last merge generated.
func (r Reporter) Merge(ctx context.Context, day report.Day) (Summary, error) {
	name, err := report.RenderFilename(r.Filename, day.Date)
	if err != nil {
		return Summary{}, err
	}
	doc, err := os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(name)))
	if errors.Is(err, fs.ErrNotExist) {
		doc, err = r.Merger.Format.RenderFile(day.Date)
	}
	if err != nil {
		return Summary{}, err
	}
	generated, err := os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(GeneratedPath(day.Date))))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Summary{}, err
	}
	merged, err := r.Merger.Merge(ctx, doc, generated, day)
	if err != nil {
		return Summary{}, err
	}
	out, err := report.ReplaceSection(doc, merged.Section, day.Date)
	if err != nil {
		return Summary{}, err
	}
	return Summary{Merged: merged, Path: name, Doc: out, GeneratedPath: GeneratedPath(day.Date)}, nil
}
