package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/diffs"
)

// DiffsPath returns the diffs file of the day that contains t in the store's
// zone: events/YYYY/MM/DD.diffs.jsonl under the data dir.
func (s *Store) DiffsPath(t time.Time) string {
	return strings.TrimSuffix(s.Path(t), ".jsonl") + ".diffs.jsonl"
}

// AppendDiffs appends rs to the diffs file of the day that contains t, under
// the file lock.
func (s *Store) AppendDiffs(ctx context.Context, t time.Time, rs ...diffs.Record) error {
	if len(rs) == 0 {
		return nil
	}
	var b bytes.Buffer
	for _, r := range rs {
		b.Write(diffs.Encode(r))
	}
	unlock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	return appendFile(s.DiffsPath(t), b.Bytes())
}

// Diffs returns the records of the diffs file of the day that contains t, as
// diffs.Decode reads them, or none without a file.
func (s *Store) Diffs(ctx context.Context, t time.Time) ([]diffs.Record, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	b, err := os.ReadFile(s.DiffsPath(t))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read diffs file: %w", err)
	}
	return diffs.Decode(b)
}
