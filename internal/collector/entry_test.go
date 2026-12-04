package collector

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
)

func TestParseEntry(t *testing.T) {
	tests := []struct {
		name string
		line string
		want Entry
	}{
		{"plain text is work", "Fix flaky test", Entry{Kind: KindWork, Text: "Fix flaky test"}},
		{"meeting prefix", "@ Sprint planning", Entry{Kind: KindMeeting, Text: "Sprint planning"}},
		{"prefix without space", "@standup", Entry{Kind: KindMeeting, Text: "standup"}},
		{"blocker prefix", "! Waiting for access", Entry{Kind: KindBlocker, Text: "Waiting for access"}},
		{"next prefix", "> Deploy to staging", Entry{Kind: KindNext, Text: "Deploy to staging"}},
		{"surrounding space", "  \t@ Retro\t ", Entry{Kind: KindMeeting, Text: "Retro"}},
		{"inner space collapses", "Pair   with QA", Entry{Kind: KindWork, Text: "Pair with QA"}},
		{
			"time range", "@ Planning 10:00-11:30",
			Entry{Kind: KindMeeting, Text: "Planning", TimeFrom: "10:00", TimeTo: "11:30"},
		},
		{"project", "Review PR #shop", Entry{Kind: KindWork, Text: "Review PR", Project: "shop"}},
		{
			"range then project", "Support QA 13:00-14:00 #shop-api",
			Entry{Kind: KindWork, Text: "Support QA", TimeFrom: "13:00", TimeTo: "14:00", Project: "shop-api"},
		},
		{
			"project then range", "Support QA #shop 13:00-14:00",
			Entry{Kind: KindWork, Text: "Support QA", TimeFrom: "13:00", TimeTo: "14:00", Project: "shop"},
		},
		{"issue reference stays text", "Fix bug #123", Entry{Kind: KindWork, Text: "Fix bug #123"}},
		{"inner hash stays text", "Fix #shop login", Entry{Kind: KindWork, Text: "Fix #shop login"}},
		{"lone hash stays text", "Tag with #", Entry{Kind: KindWork, Text: "Tag with #"}},
		{"second project is text", "Sync #a #b", Entry{Kind: KindWork, Text: "Sync #a", Project: "b"}},
		{"inner range stays text", "Moved 10:00-11:00 slot", Entry{Kind: KindWork, Text: "Moved 10:00-11:00 slot"}},
		{"prefix only in front", "Ask @lead", Entry{Kind: KindWork, Text: "Ask @lead"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseEntry(tt.line)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseEntryErrors(t *testing.T) {
	tests := []struct {
		name string
		line string
		want error
	}{
		{"empty", "", ErrNoText},
		{"blank", "   ", ErrNoText},
		{"prefix only", "@", ErrNoText},
		{"tokens only", "! 09:00-10:00 #shop", ErrNoText},
		{"hour out of range", "Call 24:00-25:00", ErrTimeRange},
		{"minute out of range", "Call 09:60-10:00", ErrTimeRange},
		{"single-digit hour", "Call 9:00-10:00", ErrTimeRange},
		{"end before start", "Call 11:00-10:00", ErrTimeRange},
		{"empty range", "Call 10:00-10:00", ErrTimeRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseEntry(tt.line)
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestParseTimeRange(t *testing.T) {
	from, to, err := ParseTimeRange(" 09:00-18:00 ")
	require.NoError(t, err)
	assert.Equal(t, "09:00", from)
	assert.Equal(t, "18:00", to)

	for _, s := range []string{"", "09:00", "09:00-", "-10:00", "0900-1000", "09:00-10:00-11:00", "ab:cd-ef:gh", "23:00-00:30"} {
		_, _, err := ParseTimeRange(s)
		assert.ErrorIs(t, err, ErrTimeRange, s)
	}
	_, _, err = ParseTimeRange("25:00-26:00")
	assert.EqualError(t, err, `invalid time range "25:00-26:00": use HH:MM-HH:MM, such as 09:00-10:30`)
	_, _, err = ParseTimeRange("11:00-10:00")
	assert.EqualError(t, err, `invalid time range "11:00-10:00": the end must be after the start`)
}

func TestParseKind(t *testing.T) {
	for _, k := range Kinds {
		got, err := ParseKind(k)
		require.NoError(t, err)
		assert.Equal(t, k, got)
	}
	_, err := ParseKind("Meeting")
	assert.EqualError(t, err, `unknown kind "Meeting": use work, meeting, blocker, next`)
}

func TestEntryNote(t *testing.T) {
	loc := time.FixedZone("UTC+7", 7*3600)
	at := time.Date(2026, 12, 1, 16, 45, 12, 0, loc)

	got := Entry{Kind: KindWork, Text: "Review", Project: "shop"}.Note(at)
	assert.Equal(t, event.Event{
		V: event.Version, ID: got.ComputeID(), Type: event.Note, Time: at,
		Kind: KindWork, Text: "Review", Project: "shop",
	}, got)
	require.NoError(t, got.Validate())

	ranged := Entry{Kind: KindMeeting, Text: "Planning", TimeFrom: "10:00", TimeTo: "11:30"}.Note(at)
	assert.Equal(t, time.Date(2026, 12, 1, 10, 0, 0, 0, loc), ranged.Time)
	assert.Equal(t, "10:00", ranged.TimeFrom)
	assert.Equal(t, "11:30", ranged.TimeTo)

	again := Entry{Kind: KindMeeting, Text: "Planning", TimeFrom: "10:00", TimeTo: "11:30"}.Note(at.Add(time.Hour))
	assert.Equal(t, ranged.ID, again.ID, "same entry and range on the same day gives the same id")
}
