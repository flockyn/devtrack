package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
)

// Names of the store's directory under the data dir and its lock file under
// the state dir.
const (
	EventsDir    = "events"
	LockFileName = "events.lock"
)

const (
	dirMode  = 0o700
	fileMode = 0o600
)

// Store appends events to one JSONL file per day and reads them back.
type Store struct {
	dir   string
	state string
	loc   *time.Location
}

// New returns a store under paths.Data whose days are calendar days in loc.
// A nil loc means time.Local.
func New(paths platform.Paths, loc *time.Location) *Store {
	if loc == nil {
		loc = time.Local
	}
	return &Store{dir: filepath.Join(paths.Data, EventsDir), state: paths.State, loc: loc}
}

// Under returns a store with s's zone and lock whose day files live under data.
func (s *Store) Under(data string) *Store {
	return &Store{dir: filepath.Join(data, EventsDir), state: s.state, loc: s.loc}
}

// Path returns the file of the day that contains t in the store's zone:
// events/YYYY/MM/DD.jsonl under the data dir.
func (s *Store) Path(t time.Time) string {
	t = t.In(s.loc)
	return filepath.Join(s.dir, t.Format("2006"), t.Format("01"), t.Format("02")+".jsonl")
}

// Append seals and validates evs, then appends each to its day file under the
// file lock. Nothing is written when any event is invalid.
func (s *Store) Append(ctx context.Context, evs ...event.Event) error {
	files, order, err := s.encode(evs)
	if err != nil || len(order) == 0 {
		return err
	}
	unlock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	for _, path := range order {
		if err := appendFile(path, files[path].Bytes()); err != nil {
			return err
		}
	}
	return nil
}

// CheckWritable creates the events directory and the lock, and writes and
// removes a file in the events directory.
func (s *Store) CheckWritable(ctx context.Context) error {
	if err := os.MkdirAll(s.dir, dirMode); err != nil {
		return fmt.Errorf("create events dir: %w", err)
	}
	unlock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	f, err := os.CreateTemp(s.dir, ".probe-*")
	if err != nil {
		return fmt.Errorf("write to events dir: %w", err)
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

// encode groups the JSON lines of evs by day file, keeping their order.
func (s *Store) encode(evs []event.Event) (map[string]*bytes.Buffer, []string, error) {
	files := map[string]*bytes.Buffer{}
	var order []string
	for _, e := range evs {
		e = e.Sealed()
		if err := e.Validate(); err != nil {
			return nil, nil, fmt.Errorf("event %s at %s: %w", e.Type, e.Time.Format(time.RFC3339), err)
		}
		line, err := json.Marshal(e)
		if err != nil {
			return nil, nil, fmt.Errorf("encode event: %w", err)
		}
		path := s.Path(e.FileTime())
		buf, ok := files[path]
		if !ok {
			buf = new(bytes.Buffer)
			files[path] = buf
			order = append(order, path)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return files, order, nil
}

// lock takes the store's file lock and returns its release func.
func (s *Store) lock(ctx context.Context) (func(), error) {
	if err := os.MkdirAll(s.state, dirMode); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	l, err := platform.Lock(ctx, filepath.Join(s.state, LockFileName))
	if err != nil {
		return nil, err
	}
	return func() { _ = l.Close() }, nil
}

// appendFile appends lines to path in one write, first ending a torn last
// line so the new lines stay whole.
func appendFile(path string, lines []byte) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return fmt.Errorf("create day dir: %w", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, fileMode)
	if err != nil {
		return fmt.Errorf("open day file: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	torn, err := endsTorn(f)
	if err != nil {
		return fmt.Errorf("check day file %s: %w", path, err)
	}
	if torn {
		lines = append([]byte{'\n'}, lines...)
	}
	if _, err := f.Write(lines); err != nil {
		return fmt.Errorf("append to %s: %w", path, err)
	}
	return nil
}

// endsTorn reports whether f is non-empty and does not end with a newline.
func endsTorn(f *os.File) (bool, error) {
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return false, err
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, info.Size()-1); err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return last[0] != '\n', nil
}

// Remove deletes the day file and diffs file of the day that contains t, if
// there are any.
func (s *Store) Remove(ctx context.Context, t time.Time) error {
	unlock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	for _, path := range []string{s.Path(t), s.DiffsPath(t)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove day files: %w", err)
		}
	}
	return nil
}
