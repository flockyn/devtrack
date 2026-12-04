package schtasks

import (
	"bytes"
	"encoding/xml"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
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
	def, err := Task{Local: time.UTC}.Definition(weekdays(), friday)
	require.NoError(t, err)
	fixtures.AssertScheduler(t, "schtasks/devtrack-daily.golden.xml", def)
}

func TestDefinitionMovesTheTimeToTheSystemZone(t *testing.T) {
	s := weekdays()
	s.Days, s.Time, s.Location = []string{"sun"}, "05:30", time.FixedZone("UTC+7", 7*3600)
	def, err := Task{Local: time.UTC}.Definition(s, friday)
	require.NoError(t, err)
	assert.Contains(t, string(def), "<StartBoundary>2026-12-05T22:30:00</StartBoundary>")
	assert.Contains(t, string(def), `
        <DaysOfWeek>
          <Saturday />
        </DaysOfWeek>
`)
}

func TestDefinitionStartsAtTheNextRun(t *testing.T) {
	def, err := Task{Local: time.UTC}.Definition(weekdays(), friday.Add(9*time.Hour))
	require.NoError(t, err)
	assert.Contains(t, string(def), "<StartBoundary>2026-12-07T17:00:00</StartBoundary>")
}

func TestDefinitionEscapesPaths(t *testing.T) {
	s := weekdays()
	s.Binary = `C:\Users\you\R&D <tools>\devtrack.exe`
	def, err := Task{Local: time.UTC}.Definition(s, friday)
	require.NoError(t, err)
	assert.Contains(t, string(def), `<Arguments>--headless "C:\Users\you\R&amp;D &lt;tools&gt;\devtrack.exe" daily</Arguments>`)
	d := xml.NewDecoder(bytes.NewReader(def))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var v struct{}
	assert.NoError(t, d.Decode(&v))
}

func TestDefinitionRejectsABadTime(t *testing.T) {
	s := weekdays()
	s.Time = "late"
	_, err := Task{}.Definition(s, friday)
	assert.EqualError(t, err, `schedule time "late" is not HH:MM`)
}
