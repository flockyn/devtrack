package pipeline_test

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

// newDaily returns a local run of day over a store holding one note, with
// the lookup skipped and pushes recorded in pushed.
func newDaily(t *testing.T) (d *pipeline.Daily, log *bytes.Buffer, pushed *[]time.Time) {
	t.Helper()
	dir := t.TempDir()
	s := store.New(platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}, time.UTC)
	require.NoError(t, s.Append(t.Context(), event.Event{Type: event.Note, Time: day.Add(9 * time.Hour), Kind: "work", Text: "standup"}.Sealed()))
	log, pushed = &bytes.Buffer{}, &[]time.Time{}
	d = &pipeline.Daily{
		Day:    day.Add(18 * time.Hour),
		Mode:   config.ModeLocal,
		Store:  s,
		Lookup: pipeline.Lookup{Skip: true},
		Push: func(_ context.Context, through time.Time) error {
			*pushed = append(*pushed, through)
			return nil
		},
		Log: log,
	}
	return d, log, pushed
}

func TestDailyCollectsLooksUpAndPushesTheDay(t *testing.T) {
	d, log, pushed := newDaily(t)

	require.NoError(t, d.Run(t.Context()))

	require.Len(t, d.Events, 1)
	assert.Equal(t, "standup", d.Events[0].Text)
	assert.Equal(t, []string{"lookup skipped on request"}, d.Found.Notes)
	assert.Equal(t, []time.Time{d.Day}, *pushed)
	assert.Regexp(t, `^collect: 1 events\n`+
		`collect: done in \S+\n`+
		`lookup: note: lookup skipped on request\n`+
		`lookup: done in \S+\n`+
		`push: done in \S+\n$`, log.String())
}
