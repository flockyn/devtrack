package report

import (
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderFileGolden(t *testing.T) {
	tests := []struct {
		format string
		date   time.Time
		golden string
	}{
		{FormatWeeklyDays, date(2025, 12, 5), "weekly-days/file_w49.golden.md"},
		{FormatWeeklyDays, date(2025, 12, 31), "weekly-days/file_2026_w01.golden.md"},
		{FormatWeeklyDays, date(2021, 1, 3), "weekly-days/file_2020_w53.golden.md"},
		{FormatDaily, date(2025, 12, 29), "daily/file_2025-12-29.golden.md"},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			f, err := LoadFormat(tt.format, nil)
			require.NoError(t, err)
			got, err := f.RenderFile(tt.date)
			require.NoError(t, err)
			assertGolden(t, tt.golden, got)
		})
	}
}

func TestRenderDayGolden(t *testing.T) {
	empty := Day{Date: date(2026, 1, 1)}
	onlyBlockers := Day{Date: date(2025, 12, 3), Blockers: []Entry{{Text: "VPN down", Time: TimeRange{From: "13:00"}}}}
	tests := []struct {
		format string
		day    Day
		golden string
	}{
		{FormatWeeklyDays, sampleDay(), "weekly-days/day_full.golden.md"},
		{FormatWeeklyDays, empty, "weekly-days/day_empty.golden.md"},
		{FormatWeeklyDays, onlyBlockers, "weekly-days/day_blockers.golden.md"},
		{FormatDaily, sampleDay(), "daily/day_full.golden.md"},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			f, err := LoadFormat(tt.format, nil)
			require.NoError(t, err)
			got, err := f.RenderDay(tt.day)
			require.NoError(t, err)
			assertGolden(t, tt.golden, got)
		})
	}
}

func TestLoadFormatFilename(t *testing.T) {
	weekly, err := LoadFormat(FormatWeeklyDays, nil)
	require.NoError(t, err)
	daily, err := LoadFormat(FormatDaily, nil)
	require.NoError(t, err)

	assert.Equal(t, WeeklyDaysFilename, weekly.Filename)
	assert.Equal(t, DailyFilename, daily.Filename)
}

func TestLoadFormatOverride(t *testing.T) {
	override := fstest.MapFS{
		"weekly-days/day.md.tmpl": {Data: []byte("## {{.Heading}}\n\n{{range .Work}}* {{.}}\n{{end}}\n\n\n")},
	}
	f, err := LoadFormat(FormatWeeklyDays, override)
	require.NoError(t, err)

	day, err := f.RenderDay(Day{Date: date(2025, 12, 5), Work: []Entry{{Text: "Write tests"}}})
	require.NoError(t, err)
	assert.Equal(t, "## Friday - Dec_05\n\n* Write tests\n", string(day))

	file, err := f.RenderFile(date(2025, 12, 5))
	require.NoError(t, err)
	assert.Contains(t, string(file), "# Weekly Activity Log - W49 (Dec_01 - Dec_05)\n", "file template falls back to the built-in one")
}

func TestLoadFormatCustom(t *testing.T) {
	override := fstest.MapFS{
		"team/file.md.tmpl": {Data: []byte("# Team {{.ISOYear}}-W{{.ISOWeek}}\n")},
		"team/day.md.tmpl":  {Data: []byte("## {{.Heading}}\n")},
	}
	f, err := LoadFormat("team", override)
	require.NoError(t, err)
	assert.Empty(t, f.Filename)

	file, err := f.RenderFile(date(2025, 12, 29))
	require.NoError(t, err)
	assert.Equal(t, "# Team 2026-W01\n", string(file))
}

func TestLoadFormatErrors(t *testing.T) {
	tests := []struct {
		name     string
		format   string
		override fstest.MapFS
		unknown  bool
	}{
		{"unknown", "monthly", nil, true},
		{"empty name", "", nil, true},
		{"escaping name", "../weekly-days", nil, true},
		{"custom without day template", "team", fstest.MapFS{"team/file.md.tmpl": {Data: []byte("# T\n")}}, true},
		{"parse error", FormatDaily, fstest.MapFS{"daily/day.md.tmpl": {Data: []byte("## {{.Heading")}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadFormat(tt.format, tt.override)
			require.Error(t, err)
			if tt.unknown {
				assert.ErrorIs(t, err, ErrUnknownFormat)
			}
		})
	}
}

func TestRenderDayUnknownField(t *testing.T) {
	override := fstest.MapFS{"daily/day.md.tmpl": {Data: []byte("## {{.Nope}}\n")}}
	f, err := LoadFormat(FormatDaily, override)
	require.NoError(t, err)

	_, err = f.RenderDay(Day{Date: date(2025, 12, 5)})
	assert.Error(t, err)
}

func TestDayView(t *testing.T) {
	v := sampleDay().View()

	assert.Equal(t, []string{"Sprint planning [10:00 - 11:00]", "Sync with infra on DB access [14:00 - 14:30]"}, v.Meetings)
	require.Len(t, v.Tasks, 3)
	assert.Equal(t, "invoice-service", v.Tasks[1].Title, "title falls back to repo")
	assert.Equal(t, TaskView{Title: "search-service", Lines: []string{"Search tuning chat [16:00 - 16:15]"}}, v.Tasks[2])
	assert.Equal(t, "Payment rollout review [15:00 - 15:30]", v.Tasks[0].Lines[3])
	assert.True(t, v.HasItems())
	assert.False(t, Day{}.View().HasItems())
}

func TestTimeRangeString(t *testing.T) {
	assert.Equal(t, "[09:00 - 12:00]", TimeRange{"09:00", "12:00"}.String())
	assert.Equal(t, "[09:00]", TimeRange{From: "09:00"}.String())
	assert.Equal(t, "[12:00]", TimeRange{To: "12:00"}.String())
	assert.Empty(t, TimeRange{}.String())
}

func TestChangeLine(t *testing.T) {
	assert.Equal(t, "web-app#7 opened", changeLine("web-app", Change{Number: 7, State: "opened"}))
	assert.Equal(t, "[web-app#main](https://example.com/b)", changeLine("web-app", Change{Branch: "main", URL: "https://example.com/b"}))
}

func TestSortedByTimeKeepsUntimedLast(t *testing.T) {
	got := sortedByTime([]Entry{{Text: "a"}, {Text: "b", Time: TimeRange{From: "11:00"}}, {Text: "c"}, {Text: "d", Time: TimeRange{From: "09:00"}}})

	assert.Equal(t, []string{"d", "b", "a", "c"}, []string{got[0].Text, got[1].Text, got[2].Text, got[3].Text})
}
