package host

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDayOfHoldsTheTimesFromItsMidnightToTheNext(t *testing.T) {
	cet := time.FixedZone("CET", 60*60)
	d := DayOf(time.Date(2026, time.December, 3, 23, 30, 0, 0, cet))
	at := func(day, hour, minute int) *time.Time {
		t := time.Date(2026, time.December, day, hour, minute, 0, 0, cet)
		return &t
	}

	assert.Equal(t, *at(3, 0, 0), d.Start)
	assert.True(t, d.Holds(at(3, 0, 0)))
	assert.True(t, d.Holds(at(3, 23, 59)))
	assert.False(t, d.Holds(at(2, 23, 59)))
	assert.False(t, d.Holds(at(4, 0, 0)))
	assert.False(t, d.Holds(nil))
	utc := time.Date(2026, time.December, 2, 23, 30, 0, 0, time.UTC)
	assert.True(t, d.Holds(&utc), "the same instant in another zone")
}
