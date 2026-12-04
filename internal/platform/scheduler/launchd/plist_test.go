package launchd

import (
	"encoding/xml"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/test/fixtures"
)

func weekdays() scheduler.Schedule {
	return scheduler.Schedule{
		Days:     []string{"mon", "tue", "wed", "thu", "fri"},
		Time:     "17:00",
		Location: time.UTC,
		Binary:   "/Users/you/My Apps/devtrack",
	}
}

func TestPlistRunsDailyOnEachDay(t *testing.T) {
	a := Agent{Logs: "/Users/you/.local/state/devtrack", Local: time.UTC}
	plist, err := a.Plist(weekdays())
	require.NoError(t, err)
	fixtures.AssertScheduler(t, "launchd/com.github.flockyn.devtrack.daily.golden.plist", plist)
}

func TestPlistMovesTheTimeToTheSystemZone(t *testing.T) {
	s := weekdays()
	s.Days, s.Time, s.Location = []string{"sun"}, "05:30", time.FixedZone("UTC+7", 7*3600)
	plist, err := Agent{Local: time.UTC}.Plist(s)
	require.NoError(t, err)
	assert.Contains(t, string(plist), `
			<key>Weekday</key>
			<integer>6</integer>
			<key>Hour</key>
			<integer>22</integer>
			<key>Minute</key>
			<integer>30</integer>
`)
}

func TestPlistEscapesPaths(t *testing.T) {
	s := weekdays()
	s.Binary = `/Users/you/R&D <tools>/devtrack`
	plist, err := Agent{Logs: `/Users/you/"state"`, Local: time.UTC}.Plist(s)
	require.NoError(t, err)
	assert.Contains(t, string(plist), "<string>/Users/you/R&amp;D &lt;tools&gt;/devtrack</string>")
	assert.Contains(t, string(plist), "<string>/Users/you/&#34;state&#34;/daily.log</string>")
	var v struct{}
	assert.NoError(t, xml.Unmarshal(plist, &v))
}

func TestPlistRejectsABadTime(t *testing.T) {
	s := weekdays()
	s.Time = "late"
	_, err := Agent{}.Plist(s)
	assert.EqualError(t, err, `schedule time "late" is not HH:MM`)
}
