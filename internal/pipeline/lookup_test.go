package pipeline_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/plugin/host"
	mocks "github.com/flockyn/devtrack/test/mocks/host"
)

var day = time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)

const remote = "git@gitlab.example.com:team/app.git"

func dayEvents() []event.Event {
	return []event.Event{
		{Type: event.Commit, Remote: remote, Branch: "feature"},
		{Type: event.Push, Remote: remote, Branch: "feature"},
		{Type: event.Commit, Remote: remote, Branch: "fix"},
		{Type: event.Note, Text: "standup"},
	}
}

func TestLookupReturnsTheChangesOfEveryHost(t *testing.T) {
	branches := []host.Branch{{Remote: remote, Name: "feature"}, {Remote: remote, Name: "fix"}}
	first, second := mocks.NewMockHost(t), mocks.NewMockHost(t)
	first.EXPECT().Changes(mock.Anything, day, branches).Return([]host.Change{{Number: 1}}, nil)
	second.EXPECT().Changes(mock.Anything, day, branches).Return([]host.Change{{Number: 2}}, nil)
	l := pipeline.Lookup{Hosts: []pipeline.Target{{Host: first}, {Host: second}}}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}, {Number: 2}}, got.Changes)
	assert.Empty(t, got.Notes)
}
