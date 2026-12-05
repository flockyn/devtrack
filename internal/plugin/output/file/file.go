package file

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin/output"
)

// Output copies the report into a folder.
type Output struct {
	dir string
}

// New makes an output from a valid [[outputs]] section.
func New(s config.Section) (*Output, error) {
	return &Output{dir: s.String("path")}, nil
}

// Publish writes the report into the folder through a temporary file, so the
// folder never holds a half-written copy. Without a report it does nothing.
func (o *Output) Publish(_ context.Context, r output.Report) error {
	if r.Path == "" {
		return nil
	}
	if err := os.MkdirAll(o.dir, 0o755); err != nil {
		return fmt.Errorf("file output: %w", err)
	}
	tmp, err := os.CreateTemp(o.dir, ".devtrack-*")
	if err != nil {
		return fmt.Errorf("file output: %w", err)
	}
	_, err = tmp.Write(r.Content)
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(o.dir, path.Base(r.Path)))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("file output: %w", err)
	}
	return nil
}
