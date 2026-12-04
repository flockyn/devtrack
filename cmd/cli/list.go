package cli

import (
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/event"
)

// shortIDLen is the number of id characters list shows.
const shortIDLen = 8

// shortID returns the leading characters of id that list shows.
func shortID(id string) string {
	return id[:min(len(id), shortIDLen)]
}

// when returns a note's time range, or else the event's clock time in loc.
func when(e event.Event, loc *time.Location) string {
	if e.TimeFrom != "" {
		return e.TimeFrom + "-" + e.TimeTo
	}
	return e.Time.In(loc).Format("15:04")
}

// kind returns a note's kind, or the type of a Git event.
func kind(e event.Event) string {
	if e.Type == event.Note {
		return e.Kind
	}
	return string(e.Type)
}

// describe returns a note's text and #project, or a Git event's repo,
// branch and subject.
func describe(e event.Event) string {
	if e.Type == event.Note {
		if e.Project != "" {
			return e.Text + " #" + e.Project
		}
		return e.Text
	}
	s := strings.TrimSpace(e.Repo + " " + e.Branch)
	if e.Subject != "" && s != "" {
		return s + ": " + e.Subject
	}
	return s + e.Subject
}
