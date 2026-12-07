package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

func TestApplyHandEditedGolden(t *testing.T) {
	friday := sampleDay()
	tuesday := Day{Date: date(2025, 12, 2), Work: []Entry{{Text: "Rewrite the cache loader", Time: TimeRange{"10:00", "17:00"}}}}
	thursday := Day{
		Date:     date(2025, 12, 4),
		Meetings: []Entry{{Text: "Retro", Time: TimeRange{"16:00", "17:00"}}, {Text: "Standup", Time: TimeRange{"09:00", "09:15"}}},
	}
	saturday := Day{Date: date(2025, 12, 6), Work: []Entry{{Text: "Hotfix for checkout", Time: TimeRange{"20:00", "21:00"}}}}
	tests := []struct {
		day    Day
		golden string
	}{
		{friday, "weekly-days/hand_edited_replace_friday.golden.md"},
		{tuesday, "weekly-days/hand_edited_replace_tuesday.golden.md"},
		{thursday, "weekly-days/hand_edited_insert_thursday.golden.md"},
		{saturday, "weekly-days/hand_edited_insert_saturday.golden.md"},
	}
	f, err := LoadFormat(FormatWeeklyDays, nil)
	require.NoError(t, err)
	input := fixtures.Report(t, "weekly-days/hand_edited.input.md")
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			got, err := f.Apply(input, tt.day)
			require.NoError(t, err)
			fixtures.AssertReport(t, tt.golden, got)

			again, err := f.Apply(got, tt.day)
			require.NoError(t, err)
			assert.Equal(t, string(got), string(again), "applying the same day twice changes nothing")
		})
	}
}

func TestApplyKeepsBytesOutsideSection(t *testing.T) {
	f, err := LoadFormat(FormatWeeklyDays, nil)
	require.NoError(t, err)
	input := string(fixtures.Report(t, "weekly-days/hand_edited.input.md"))

	got, err := f.Apply([]byte(input), sampleDay())
	require.NoError(t, err)

	start := strings.Index(input, "## Friday - Dec_05\n\n- Item")
	end := strings.Index(input, "Hand-written summary")
	require.Positive(t, start)
	assert.True(t, strings.HasPrefix(string(got), input[:start]), "text before the section is unchanged")
	assert.True(t, strings.HasSuffix(string(got), input[end:]), "text after the section is unchanged")
	assert.Contains(t, string(got), "## Friday - Dec_05\necho", "the fenced lookalike heading is untouched")
}

func TestApplyNewFileGolden(t *testing.T) {
	tests := []struct {
		format string
		day    Day
		golden string
	}{
		{FormatWeeklyDays, sampleDay(), "weekly-days/new_w49_friday.golden.md"},
		{FormatWeeklyDays, Day{Date: date(2026, 1, 1), Work: []Entry{{Text: "Year-end on-call", Time: TimeRange{"09:00", "13:00"}}}}, "weekly-days/new_2026_w01_thursday.golden.md"},
		{FormatWeeklyDays, Day{Date: date(2021, 1, 3), Work: []Entry{{Text: "Weekend migration check"}}}, "weekly-days/new_2020_w53_sunday.golden.md"},
		{FormatDaily, Day{Date: date(2025, 12, 29), Next: []Entry{{Text: "Plan the new year"}}}, "daily/new_2025-12-29.golden.md"},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			f, err := LoadFormat(tt.format, nil)
			require.NoError(t, err)
			got, err := f.Apply(nil, tt.day)
			require.NoError(t, err)
			fixtures.AssertReport(t, tt.golden, got)
		})
	}
}

func TestApplyDailyExistingGolden(t *testing.T) {
	f, err := LoadFormat(FormatDaily, nil)
	require.NoError(t, err)

	got, err := f.Apply(fixtures.Report(t, "daily/existing.input.md"), sampleDay())
	require.NoError(t, err)
	fixtures.AssertReport(t, "daily/existing_replace.golden.md", got)
}

func TestReplaceSection(t *testing.T) {
	section := []byte("## Friday - Dec_05\n\n- New\n")
	tests := []struct {
		name string
		doc  string
		want string
	}{
		{"empty doc", "", "## Friday - Dec_05\n\n- New\n"},
		{"no trailing newline", "# Title", "# Title\n\n## Friday - Dec_05\n\n- New\n"},
		{"no other days", "# Title\n\n## Notes\n", "# Title\n\n## Notes\n\n## Friday - Dec_05\n\n- New\n"},
		{"before later day", "# T\n\n## Saturday - Dec_06\n\n- x\n", "# T\n\n## Friday - Dec_05\n\n- New\n\n## Saturday - Dec_06\n\n- x\n"},
		{"other week ignored", "# T\n\n## Monday - Dec_08\n", "# T\n\n## Monday - Dec_08\n\n## Friday - Dec_05\n\n- New\n"},
		{"setext heading replaced", "# T\n\nFriday - Dec_05\n---\n\n- Old\n\n## Notes\n", "# T\n\n## Friday - Dec_05\n\n- New\n\n## Notes\n"},
		{"level must match", "# T\n\n### Friday - Dec_05\n", "# T\n\n### Friday - Dec_05\n\n## Friday - Dec_05\n\n- New\n"},
		{"heading in list not top level", "- ## Friday - Dec_05\n", "- ## Friday - Dec_05\n\n## Friday - Dec_05\n\n- New\n"},
		{"empty heading bounds section", "## Friday - Dec_05\n\n- Old\n\n##\n\nkept\n", "## Friday - Dec_05\n\n- New\n\n##\n\nkept\n"},
		{"crlf", "# T\r\n\r\n## Friday - Dec_05\r\n\r\n- Old\r\n\r\n## Notes\r\n", "# T\r\n\r\n## Friday - Dec_05\n\n- New\n\n## Notes\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ReplaceSection([]byte(tt.doc), section, date(2025, 12, 5))
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestReplaceSectionNeedsHeading(t *testing.T) {
	for _, section := range []string{"", "- no heading\n", "text\n\n## Friday - Dec_05\n"} {
		_, err := ReplaceSection([]byte("# T\n"), []byte(section), date(2025, 12, 5))
		assert.ErrorIs(t, err, ErrNoHeading, section)
	}
}

func TestUpdateFile(t *testing.T) {
	f, err := LoadFormat(FormatWeeklyDays, nil)
	require.NoError(t, err)
	name, err := RenderFilename(f.Filename, date(2025, 12, 31))
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), filepath.FromSlash(name))

	wednesday := Day{Date: date(2025, 12, 31), Work: []Entry{{Text: "First run"}}}
	require.NoError(t, f.UpdateFile(path, wednesday))
	first, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(first), "# Weekly Activity Log - W01 (Dec_29 - Jan_02)\n")
	assert.Contains(t, string(first), "## Wednesday - Dec_31\n\n**✅ Done**\n\n- **First run**\n\n## Thursday - Jan_01\n")

	wednesday.Work[0].Text = "Second run"
	require.NoError(t, f.UpdateFile(path, wednesday))
	second, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, strings.Replace(string(first), "First run", "Second run", 1), string(second))
}

func TestUpdateFileErrors(t *testing.T) {
	f, err := LoadFormat(FormatDaily, nil)
	require.NoError(t, err)
	dir := t.TempDir()

	assert.Error(t, f.UpdateFile(dir, Day{Date: date(2025, 12, 5)}), "path is a directory")

	blocker := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o644))
	assert.Error(t, f.UpdateFile(filepath.Join(blocker, "sub", "day.md"), Day{Date: date(2025, 12, 5)}), "parent is a file")
}

func TestApplyDayTemplateWithoutHeading(t *testing.T) {
	override := fstest.MapFS{"daily/day.md.tmpl": {Data: []byte("{{range .Work}}- {{.}}\n{{end}}")}}
	f, err := LoadFormat(FormatDaily, override)
	require.NoError(t, err)

	_, err = f.Apply(nil, Day{Date: date(2025, 12, 5), Work: []Entry{{Text: "x"}}})
	assert.ErrorIs(t, err, ErrNoHeading)
}

func TestFindSection(t *testing.T) {
	doc := fixtures.Report(t, "weekly-days/hand_edited.input.md")

	assert.Equal(t, "## Friday - Dec_05\n\n- Item from an earlier run\n\n\n",
		string(findSection(doc, []byte("## Friday - Dec_05\n- new\n"))))
	assert.Equal(t, "## Wednesday - Dec_03\n", string(findSection(doc, []byte("## Wednesday - Dec_03\n"))))
	assert.Nil(t, findSection(doc, []byte("## Thursday - Dec_04\n")))
	assert.Nil(t, findSection(doc, []byte("no heading\n")))
}
