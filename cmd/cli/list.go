package cli

import (
	"time"

	"github.com/flockyn/devtrack/internal/event"
)

// shortID returns the leading characters of an id.
func shortID(id string) string {
	return ""
}

// when returns an event's time.
func when(e event.Event, loc *time.Location) string {
	return ""
}

// kind returns an event's kind.
func kind(e event.Event) string {
	return ""
}

// describe returns an event's description.
func describe(e event.Event) string {
	return ""
}
