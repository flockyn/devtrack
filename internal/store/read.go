package store

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/event"
)

// Day returns the events of the day that contains t in the store's zone,
// sorted by time, without duplicates, and with note corrections applied.
// Lines that are not valid events are skipped.
func (s *Store) Day(ctx context.Context, t time.Time) ([]event.Event, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	evs, err := readFile(s.Path(t))
	if err != nil {
		return nil, err
	}
	return fold(evs), nil
}

// Raw returns the valid events of the day that contains t in the store's
// zone, in file order and without repeated ids. Corrections are kept as events.
func (s *Store) Raw(ctx context.Context, t time.Time) ([]event.Event, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	evs, err := readFile(s.Path(t))
	if err != nil {
		return nil, err
	}
	return unique(evs), nil
}

// unique returns evs without repeated ids, keeping the first copy of each.
func unique(evs []event.Event) []event.Event {
	seen := make(map[string]bool, len(evs))
	out := evs[:0:0]
	for _, e := range evs {
		if !seen[e.ID] {
			seen[e.ID] = true
			out = append(out, e)
		}
	}
	return out
}

// Find returns the events of every day whose id starts with prefix, read as
// Day reads them, oldest day first.
func (s *Store) Find(ctx context.Context, prefix string) ([]event.Event, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	paths, err := s.dayFiles()
	if err != nil {
		return nil, err
	}
	var found []event.Event
	for _, path := range paths {
		evs, err := readFile(path)
		if err != nil {
			return nil, err
		}
		for _, e := range fold(evs) {
			if strings.HasPrefix(e.ID, prefix) {
				found = append(found, e)
			}
		}
	}
	return found, nil
}

// LastWrite returns the latest modification time of the day files, or the
// zero time when there are none.
func (s *Store) LastWrite(ctx context.Context) (time.Time, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return time.Time{}, err
	}
	defer unlock()
	paths, err := s.dayFiles()
	if err != nil {
		return time.Time{}, err
	}
	var last time.Time
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return time.Time{}, fmt.Errorf("check day file: %w", err)
		}
		if info.ModTime().After(last) {
			last = info.ModTime()
		}
	}
	return last, nil
}

// DayChanged returns when the events or diffs file of the day that contains
// t in the store's zone was last written, or the zero time without either.
func (s *Store) DayChanged(ctx context.Context, t time.Time) (time.Time, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return time.Time{}, err
	}
	defer unlock()
	var last time.Time
	for _, path := range []string{s.Path(t), s.DiffsPath(t)} {
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return time.Time{}, fmt.Errorf("check day file: %w", err)
		}
		if info.ModTime().After(last) {
			last = info.ModTime()
		}
	}
	return last, nil
}

// Days returns the start of each day from the day of from through the day of
// through, in the store's zone, that has a day file, oldest first.
func (s *Store) Days(ctx context.Context, from, through time.Time) ([]time.Time, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	paths, err := s.dayFiles()
	if err != nil {
		return nil, err
	}
	first, last := s.dayStart(from), s.dayStart(through)
	var days []time.Time
	for _, path := range paths {
		rel, err := filepath.Rel(s.dir, path)
		if err != nil {
			return nil, fmt.Errorf("locate day file: %w", err)
		}
		day, err := time.ParseInLocation("2006/01/02.jsonl", filepath.ToSlash(rel), s.loc)
		if err != nil {
			continue
		}
		if !day.Before(first) && !day.After(last) {
			days = append(days, day)
		}
	}
	return days, nil
}

// dayStart returns midnight of the day that contains t in the store's zone.
func (s *Store) dayStart(t time.Time) time.Time {
	t = t.In(s.loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, s.loc)
}

var dayFileRE = regexp.MustCompile(`^[0-9]{4}/[0-9]{2}/[0-9]{2}\.jsonl$`)

// dayFiles returns the paths of the store's day files in date order.
func (s *Store) dayFiles() ([]string, error) {
	var paths []string
	err := filepath.WalkDir(s.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(s.dir, path)
		if err == nil && !d.IsDir() && dayFileRE.MatchString(filepath.ToSlash(rel)) {
			paths = append(paths, path)
		}
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list day files: %w", err)
	}
	return paths, nil
}

// readFile returns the valid events in path in file order, or none when the
// file does not exist.
func readFile(path string) ([]event.Event, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open day file: %w", err)
	}
	defer func() { _ = f.Close() }()
	return decode(f)
}

// decode parses JSONL from r, skipping blank, malformed and invalid lines,
// and refusing an event of a newer version. It accepts LF and CRLF line endings.
func decode(r io.Reader) ([]event.Event, error) {
	br := bufio.NewReader(r)
	var evs []event.Event
	for {
		line, err := br.ReadBytes('\n')
		e, ok, perr := parse(line)
		if perr != nil {
			return nil, perr
		}
		if ok {
			evs = append(evs, e)
		}
		if errors.Is(err, io.EOF) {
			return evs, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read day file: %w", err)
		}
	}
}

// parse returns the event on line, false for a line to skip, and an error
// for an event of a newer version, which this build must not drop.
func parse(line []byte) (event.Event, bool, error) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return event.Event{}, false, nil
	}
	var e event.Event
	if err := json.Unmarshal(line, &e); err != nil {
		return event.Event{}, false, nil
	}
	if err := e.Validate(); err != nil {
		if errors.Is(err, event.ErrNewerVersion) {
			return event.Event{}, false, fmt.Errorf("read day file: %w", err)
		}
		return event.Event{}, false, nil
	}
	return e, true, nil
}

// fold drops repeated ids, applies corrections to their notes in file order
// and sorts the rest by time, then id.
func fold(evs []event.Event) []event.Event {
	notes := map[string]int{}
	var out, corrections []event.Event
	for _, e := range unique(evs) {
		switch {
		case e.Type.IsCorrection():
			corrections = append(corrections, e)
			continue
		case e.Type == event.Note:
			notes[e.ID] = len(out)
		}
		out = append(out, e)
	}
	removed := make([]bool, len(out))
	for _, c := range corrections {
		i, ok := notes[c.Target]
		if !ok || removed[i] {
			continue
		}
		updated, keep, err := out[i].Apply(c)
		if err == nil {
			out[i], removed[i] = updated, !keep
		}
	}
	kept := out[:0]
	for i, e := range out {
		if !removed[i] {
			kept = append(kept, e)
		}
	}
	slices.SortFunc(kept, func(a, b event.Event) int {
		if c := a.Time.Compare(b.Time); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return kept
}
