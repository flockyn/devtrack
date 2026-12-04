package systemd

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/test/fixtures"
)

func weekdays(t *testing.T) scheduler.Schedule {
	t.Helper()
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	require.NoError(t, err)
	return scheduler.Schedule{
		Days:     []string{"mon", "tue", "wed", "thu", "fri"},
		Time:     "17:00",
		Location: jakarta,
		Binary:   "/home/you/My Apps/devtrack",
	}
}

func TestUnitsRenderAPersistentTimer(t *testing.T) {
	service, timer, err := Units(weekdays(t))
	require.NoError(t, err)
	fixtures.AssertScheduler(t, "systemd/devtrack-daily.golden.service", service)
	fixtures.AssertScheduler(t, "systemd/devtrack-daily.golden.timer", timer)
}

func TestUnitsUseTheSystemZoneWhenNoneIsSet(t *testing.T) {
	s := weekdays(t)
	s.Days, s.Time, s.Location = []string{"sat"}, "07:05", time.Local
	_, timer, err := Units(s)
	require.NoError(t, err)
	assert.Contains(t, string(timer), "\nOnCalendar=Sat *-*-* 07:05:00\n")
}

func TestUnitsEscapeTheBinary(t *testing.T) {
	s := weekdays(t)
	s.Binary = `/opt/100%/$HOME/"x"\devtrack`
	service, _, err := Units(s)
	require.NoError(t, err)
	assert.Contains(t, string(service), "\nExecStart=\"/opt/100%%/$$HOME/\\\"x\\\"\\\\devtrack\" daily\n")
}

func TestUnitsRejectABadTime(t *testing.T) {
	s := weekdays(t)
	s.Time = "late"
	_, _, err := Units(s)
	assert.EqualError(t, err, `schedule time "late" is not HH:MM`)
}
