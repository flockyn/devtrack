package report

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const weeklyPattern = WeeklyDaysFilename

func TestRenderFilename(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		date    time.Time
		want    string
	}{
		{"weekly mid year", weeklyPattern, date(2025, 12, 5), "logs/2025/2025_W49_Dec_01-Dec_05.md"},
		{"weekly single digit week", weeklyPattern, date(2025, 3, 4), "logs/2025/2025_W10_Mar_03-Mar_07.md"},
		{"weekly dec 29 belongs to next iso year", weeklyPattern, date(2025, 12, 29), "logs/2026/2026_W01_Dec_29-Jan_02.md"},
		{"weekly jan 2 same file", weeklyPattern, date(2026, 1, 2), "logs/2026/2026_W01_Dec_29-Jan_02.md"},
		{"weekly week 53", weeklyPattern, date(2020, 12, 31), "logs/2020/2020_W53_Dec_28-Jan_01.md"},
		{"weekly jan 3 still week 53", weeklyPattern, date(2021, 1, 3), "logs/2020/2020_W53_Dec_28-Jan_01.md"},
		{"daily", DailyFilename, date(2025, 12, 29), "logs/2026/2025-12-29.md"},
		{"calendar year", "archive/{{.Year}}.zip", date(2025, 12, 29), "archive/2025.zip"},
		{"weekday", "{{.Date}}_{{.Weekday}}.md", date(2025, 12, 5), "2025-12-05_Friday.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RenderFilename(tt.pattern, tt.date)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRenderFilenameErrors(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		invalid bool
	}{
		{"parse error", "logs/{{.ISOYear", false},
		{"unknown field", "logs/{{.Quarter}}.md", false},
		{"absolute", "/logs/{{.Date}}.md", true},
		{"parent", "../{{.Date}}.md", true},
		{"dot segment", "logs/./{{.Date}}.md", true},
		{"empty", "", true},
		{"trailing slash", "logs/", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := RenderFilename(tt.pattern, date(2025, 12, 5))
			require.Error(t, err)
			if tt.invalid {
				assert.ErrorIs(t, err, ErrInvalidFilename)
			}
		})
	}
}

func TestPeriodOf(t *testing.T) {
	p := PeriodOf(date(2026, 1, 1))

	assert.Equal(t, Period{
		ISOYear: "2026",
		ISOWeek: "01",
		Monday:  "Dec_29",
		Friday:  "Jan_02",
		Date:    "2026-01-01",
		Year:    "2026",
		Weekday: "Thursday",
		Heading: "Thursday - Jan_01",
		Weekdays: []string{
			"Monday - Dec_29", "Tuesday - Dec_30", "Wednesday - Dec_31",
			"Thursday - Jan_01", "Friday - Jan_02",
		},
	}, p)
}
