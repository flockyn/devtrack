package cli

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/flockyn/devtrack/internal/event"
)

func TestShortID(t *testing.T) {
	assert.Equal(t, "0123abcd", shortID("0123abcdef456789"))
	assert.Equal(t, "abc", shortID("abc"))
}

func TestDescribe(t *testing.T) {
	tests := []struct {
		e    event.Event
		want string
	}{
		{event.Event{Type: event.Note, Text: "Plan"}, "Plan"},
		{event.Event{Type: event.Note, Text: "Plan", Project: "app"}, "Plan #app"},
		{event.Event{Type: event.Commit, Repo: "app", Subject: "Fix"}, "app: Fix"},
		{event.Event{Type: event.Commit, Subject: "Fix"}, "Fix"},
		{event.Event{Type: event.Checkout, Repo: "app", Branch: "main"}, "app main"},
		{event.Event{Type: event.Rewrite}, ""},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, describe(tt.e))
	}
}

func TestWhenAndKind(t *testing.T) {
	at := time.Date(2026, 12, 1, 2, 5, 0, 0, time.UTC)
	assert.Equal(t, "09:05", when(event.Event{Type: event.Commit, Time: at}, jakarta))
	assert.Equal(t, "09:00-10:00", when(event.Event{Type: event.Note, Time: at, TimeFrom: "09:00", TimeTo: "10:00"}, jakarta))
	assert.Equal(t, "commit", kind(event.Event{Type: event.Commit, Kind: "ignored"}))
	assert.Equal(t, "blocker", kind(event.Event{Type: event.Note, Kind: "blocker"}))
}
