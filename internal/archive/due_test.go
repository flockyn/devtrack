package archive

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDueAfterTheLastISOWeekAndTheGrace(t *testing.T) {
	week := 7 * 24 * time.Hour
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 9, 0, 0, 0, time.UTC) }
	tests := []struct {
		name  string
		year  int
		now   time.Time
		grace time.Duration
		want  bool
	}{
		{"last iso week ends on dec 28", 2025, day(2026, 1, 4), week, false},
		{"grace over after dec 28", 2025, day(2026, 1, 5), week, true},
		{"last iso week ends in january", 2026, day(2027, 1, 10), week, false},
		{"grace over after jan 3", 2026, day(2027, 1, 11), week, true},
		{"no grace", 2026, day(2027, 1, 4), 0, true},
		{"week not over", 2026, day(2027, 1, 3), 0, false},
		{"a later year", 2024, day(2026, 6, 1), week, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Due(tt.year, tt.now, tt.grace))
		})
	}
}
