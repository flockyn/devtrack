package schtasks

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/test/fixtures"
)

// friday is a Friday morning before the weekday run.
var friday = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

func weekdays() scheduler.Schedule {
	return scheduler.Schedule{
		Days:     []string{"mon", "tue", "wed", "thu", "fri"},
		Time:     "17:00",
		Location: time.UTC,
		Binary:   `C:\Users\you\My Apps\devtrack.exe`,
	}
}

func TestDefinitionRunsDailyOnEachDay(t *testing.T) {
	xml, err := Task{Local: time.UTC}.Definition(weekdays(), friday)
	require.NoError(t, err)
	fixtures.AssertScheduler(t, "schtasks/devtrack-daily.golden.xml", xml)
}
