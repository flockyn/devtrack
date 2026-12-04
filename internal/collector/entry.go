package collector

import (
	"errors"
	"time"

	"github.com/flockyn/devtrack/internal/event"
)

// Note kinds.
const (
	KindWork    = "work"
	KindMeeting = "meeting"
	KindBlocker = "blocker"
	KindNext    = "next"
)

// Kinds lists the note kinds in their usual order.
var Kinds = []string{KindWork, KindMeeting, KindBlocker, KindNext}

// Parse errors returned by ParseEntry, ParseTimeRange and ParseKind.
var (
	ErrNoText    = errors.New("entry has no text")
	ErrTimeRange = errors.New("invalid time range")
	ErrKind      = errors.New("unknown kind")
)

// Entry is a parsed manual entry.
type Entry struct {
	Kind     string
	Text     string
	TimeFrom string // "HH:MM", empty when no range is given
	TimeTo   string
	Project  string
}

// ParseEntry parses one quick-add line.
func ParseEntry(line string) (Entry, error) {
	return Entry{}, nil
}

// ParseTimeRange parses "HH:MM-HH:MM".
func ParseTimeRange(s string) (from, to string, err error) {
	return "", "", nil
}

// ParseKind returns s when it is one of Kinds, else an error.
func ParseKind(s string) (string, error) {
	return "", nil
}

// Note returns the sealed note event for e.
func (e Entry) Note(at time.Time) event.Event {
	return event.Event{}
}
