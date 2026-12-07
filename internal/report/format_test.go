package report

import (
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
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
			fixtures.AssertReport(t, tt.golden, got)
		})
	}
}

func TestRenderDayGolden(t *testing.T) {
	empty := Day{Date: date(2026, 1, 1)}
	onlyBlockers := Day{Date: date(2025, 12, 3), Blockers: []Entry{{Text: "VPN down", Time: TimeRange{From: "13:00"}}}}
	withBlocker := standupDay()
	withBlocker.Blockers = []Entry{{Text: "Waiting for the payment sandbox key"}}
	tests := []struct {
		format string
		day    Day
		golden string
	}{
		{FormatWeeklyDays, sampleDay(), "weekly-days/day_full.golden.md"},
		{FormatWeeklyDays, empty, "weekly-days/day_empty.golden.md"},
		{FormatWeeklyDays, onlyBlockers, "weekly-days/day_blockers.golden.md"},
		{FormatDaily, sampleDay(), "daily/day_full.golden.md"},
		{FormatWeeklyDays, standupDay(), "weekly-days/day_standup.golden.md"},
		{FormatWeeklyDays, withBlocker, "weekly-days/day_standup_blockers.golden.md"},
		{FormatDaily, standupDay(), "daily/day_standup.golden.md"},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			f, err := LoadFormat(tt.format, nil)
			require.NoError(t, err)
			got, err := f.RenderDay(tt.day)
			require.NoError(t, err)
			fixtures.AssertReport(t, tt.golden, got)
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

func TestVersion1CustomFormatRendersEveryField(t *testing.T) {
	override := fstest.MapFS{
		"team/file.md.tmpl": {Data: fixtures.V1(t, "format/team/file.md.tmpl")},
		"team/day.md.tmpl":  {Data: fixtures.V1(t, "format/team/day.md.tmpl")},
	}
	f, err := LoadFormat("team", override)
	require.NoError(t, err)

	file, err := f.RenderFile(date(2025, 12, 31))
	require.NoError(t, err)
	day, err := f.RenderDay(Day{
		Date:     date(2025, 12, 31),
		Work:     []Entry{{Text: "Review", Time: TimeRange{From: "09:00", To: "10:00"}}},
		Meetings: []Entry{{Text: "Standup"}},
		Tasks:    []Task{{Repo: "app", Lines: []string{"Add login form"}}},
		Blockers: []Entry{{Text: "VPN down"}},
		Next:     []Entry{{Text: "Deploy"}},
	})
	require.NoError(t, err)

	assert.Equal(t, "# 2026-W01 Dec_29 to Jan_02, from Wednesday 2025-12-31 (2025)\n\n"+
		"## Monday - Dec_29\n\n## Tuesday - Dec_30\n\n## Wednesday - Dec_31\n\n"+
		"## Thursday - Jan_01\n\n## Friday - Jan_02\n", string(file))
	assert.Equal(t, "## Wednesday - Dec_31 (2025-12-31)\n- Review [09:00 - 10:00]\n- meeting: Standup\n"+
		"- app\n    - Add login form\n- blocker: VPN down\n- next: Deploy\n", string(day))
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
