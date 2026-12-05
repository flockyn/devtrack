package file

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/output"
)

// init registers the output under the built-in file spec, so config
// validation stays the same.
func init() {
	spec, ok := config.Lookup(config.KindOutput, "file")
	if !ok {
		panic("file: no built-in config spec")
	}
	plugin.Register(config.KindOutput, "file", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// Output copies the report into a folder.
type Output struct {
	dir string
}

// New makes an output from a valid [[outputs]] section, expanding a leading ~
// in its path.
func New(s config.Section) (*Output, error) {
	dir, err := platform.ExpandHome(s.String("path"), platform.SystemEnv().Home)
	if err != nil {
		return nil, fmt.Errorf("file output path %w", err)
	}
	return &Output{dir: dir}, nil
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
