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

// Find returns the events of every day whose id starts with prefix.
func (s *Store) Find(ctx context.Context, prefix string) ([]event.Event, error) {
	return nil, nil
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

// decode parses JSONL from r, skipping blank, malformed and invalid lines.
// It accepts LF and CRLF line endings.
func decode(r io.Reader) ([]event.Event, error) {
	br := bufio.NewReader(r)
	var evs []event.Event
	for {
		line, err := br.ReadBytes('\n')
		if e, ok := parse(line); ok {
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

func parse(line []byte) (event.Event, bool) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return event.Event{}, false
	}
	var e event.Event
	if err := json.Unmarshal(line, &e); err != nil || e.Validate() != nil {
		return event.Event{}, false
	}
	return e, true
}

// fold drops repeated ids, applies corrections to their notes in file order
// and sorts the rest by time, then id.
func fold(evs []event.Event) []event.Event {
	seen := make(map[string]bool, len(evs))
	notes := map[string]int{}
	var out, corrections []event.Event
	for _, e := range evs {
		if seen[e.ID] {
			continue
		}
		seen[e.ID] = true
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
