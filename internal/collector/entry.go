package collector

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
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

var (
	clockRE = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	rangeRE = regexp.MustCompile(`^[0-9]+:[0-9]+-[0-9]+:[0-9]+$`)
	issueRE = regexp.MustCompile(`^#[0-9]+$`)
)

var prefixKinds = map[byte]string{'@': KindMeeting, '!': KindBlocker, '>': KindNext}

// Entry is a parsed manual entry.
type Entry struct {
	Kind     string
	Text     string
	TimeFrom string // "HH:MM", empty when no range is given
	TimeTo   string
	Project  string
}

// ParseEntry parses one quick-add line: an optional kind prefix, the text,
// then an optional time range and #project in any order.
func ParseEntry(line string) (Entry, error) {
	s := strings.TrimSpace(line)
	e := Entry{Kind: KindWork}
	if s != "" {
		if kind, ok := prefixKinds[s[0]]; ok {
			e.Kind, s = kind, s[1:]
		}
	}
	fields := strings.Fields(s)
	for len(fields) > 0 {
		last := fields[len(fields)-1]
		switch {
		case e.Project == "" && len(last) > 1 && last[0] == '#' && !issueRE.MatchString(last):
			e.Project = last[1:]
		case e.TimeFrom == "" && rangeRE.MatchString(last):
			from, to, err := ParseTimeRange(last)
			if err != nil {
				return Entry{}, err
			}
			e.TimeFrom, e.TimeTo = from, to
		default:
			e.Text = strings.Join(fields, " ")
			return e, nil
		}
		fields = fields[:len(fields)-1]
	}
	return Entry{}, ErrNoText
}

// ParseTimeRange parses "HH:MM-HH:MM" on a 24-hour clock, with the start
// before the end.
func ParseTimeRange(s string) (from, to string, err error) {
	from, to, ok := strings.Cut(strings.TrimSpace(s), "-")
	if !ok || !clockRE.MatchString(from) || !clockRE.MatchString(to) {
		return "", "", fmt.Errorf("%w %q: use HH:MM-HH:MM, such as 09:00-10:30", ErrTimeRange, s)
	}
	if from >= to {
		return "", "", fmt.Errorf("%w %q: the end must be after the start", ErrTimeRange, s)
	}
	return from, to, nil
}

// ParseDay returns at moved to date, a YYYY-MM-DD day in at's zone.
func ParseDay(date string, at time.Time) (time.Time, error) {
	d, err := time.ParseInLocation(time.DateOnly, date, at.Location())
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: use YYYY-MM-DD", date)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), at.Hour(), at.Minute(), at.Second(), at.Nanosecond(), at.Location()), nil
}

// ParseKind returns s when it is one of Kinds, else an error.
func ParseKind(s string) (string, error) {
	if slices.Contains(Kinds, s) {
		return s, nil
	}
	return "", fmt.Errorf("%w %q: use %s", ErrKind, s, strings.Join(Kinds, ", "))
}

// Note returns the sealed note event for e on the day of at, timed at the
// start of its range when it has one, else at at.
func (e Entry) Note(at time.Time) event.Event {
	if e.TimeFrom != "" {
		clock, _ := time.Parse("15:04", e.TimeFrom)
		at = time.Date(at.Year(), at.Month(), at.Day(), clock.Hour(), clock.Minute(), 0, 0, at.Location())
	}
	return event.Event{
		Type: event.Note, Time: at, Kind: e.Kind, Text: e.Text,
		TimeFrom: e.TimeFrom, TimeTo: e.TimeTo, Project: e.Project,
	}.Sealed()
}
