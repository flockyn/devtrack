package scheduler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var jakarta = mustLoad("Asia/Jakarta")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func TestNextRun(t *testing.T) {
	weekdays := Schedule{Days: []string{"mon", "tue", "wed", "thu", "fri"}, Time: "17:00", Location: jakarta}
	friday := func(hour, minute int) time.Time { return time.Date(2026, 12, 4, hour, minute, 0, 0, jakarta) }
	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"later today", friday(9, 0), friday(17, 0)},
		{"at the time moves on", friday(17, 0), time.Date(2026, 12, 7, 17, 0, 0, 0, jakarta)},
		{"skips the weekend", friday(18, 0), time.Date(2026, 12, 7, 17, 0, 0, 0, jakarta)},
		{"from another zone", friday(9, 0).In(time.UTC), friday(17, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := weekdays.Next(tt.now)
			require.NoError(t, err)
			assert.True(t, tt.want.Equal(got), "want %s, got %s", tt.want, got)
		})
	}
}

func TestNextRunRejectsBadSchedules(t *testing.T) {
	now := time.Now()
	_, err := Schedule{Days: []string{"mon"}, Time: "5pm", Location: jakarta}.Next(now)
	assert.EqualError(t, err, `schedule time "5pm" is not HH:MM`)
	_, err = Schedule{Days: []string{"someday"}, Time: "17:00", Location: jakarta}.Next(now)
	assert.EqualError(t, err, `schedule has no valid day in [someday]`)
}
