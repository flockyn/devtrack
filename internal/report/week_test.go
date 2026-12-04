package report

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestWeekOf(t *testing.T) {
	tests := []struct {
		name   string
		date   time.Time
		year   int
		number int
		monday time.Time
		friday time.Time
	}{
		{"monday starts next iso year", date(2025, 12, 29), 2026, 1, date(2025, 12, 29), date(2026, 1, 2)},
		{"new year's day in week 1", date(2026, 1, 1), 2026, 1, date(2025, 12, 29), date(2026, 1, 2)},
		{"sunday ends week 1", date(2026, 1, 4), 2026, 1, date(2025, 12, 29), date(2026, 1, 2)},
		{"dec 31 in week 53", date(2020, 12, 31), 2020, 53, date(2020, 12, 28), date(2021, 1, 1)},
		{"jan 3 still previous year's week 53", date(2021, 1, 3), 2020, 53, date(2020, 12, 28), date(2021, 1, 1)},
		{"jan 4 starts week 1", date(2021, 1, 4), 2021, 1, date(2021, 1, 4), date(2021, 1, 8)},
		{"jan 1 in previous year's week 52", date(2023, 1, 1), 2022, 52, date(2022, 12, 26), date(2022, 12, 30)},
		{"mid year", date(2025, 12, 5), 2025, 49, date(2025, 12, 1), date(2025, 12, 5)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := WeekOf(tt.date)
			assert.Equal(t, tt.year, w.Year)
			assert.Equal(t, tt.number, w.Number)
			assert.Equal(t, tt.monday, w.Monday)
			assert.Equal(t, tt.friday, w.Friday())
		})
	}
}

func TestWeekOfKeepsLocationAndDropsClock(t *testing.T) {
	loc := time.FixedZone("UTC+7", 7*60*60)
	w := WeekOf(time.Date(2025, 12, 31, 23, 30, 0, 0, loc))

	assert.Equal(t, time.Date(2025, 12, 29, 0, 0, 0, 0, loc), w.Monday)
	assert.Equal(t, time.Date(2026, 1, 4, 0, 0, 0, 0, loc), w.Sunday())
}
