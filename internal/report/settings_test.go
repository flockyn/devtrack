package report

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSettingsHoldTheTemplatesThePromptAndTheReportSettings(t *testing.T) {
	f, err := LoadFormat(FormatDaily, nil)
	require.NoError(t, err)
	m := Merger{Format: f, Prompt: "Merge it.\n", Language: "Indonesian"}
	day, err := embedded.ReadFile("templates/daily/day.md.tmpl")
	require.NoError(t, err)
	file, err := embedded.ReadFile("templates/daily/file.md.tmpl")
	require.NoError(t, err)

	got, err := m.Settings(DailyFilename, "pdf")

	require.NoError(t, err)
	assert.Equal(t, map[string][]byte{
		"daily/day.md.tmpl":  day,
		"daily/file.md.tmpl": file,
		"prompt.md":          []byte("Merge it.\n"),
		"report.toml": []byte("format = 'daily'\n" +
			"filename = 'logs/{{.ISOYear}}/{{.Date}}.md'\n" +
			"language = 'Indonesian'\n" +
			"drive_format = 'pdf'\n"),
	}, got)
}

func TestSettingsLeaveOutAnEmptyDriveFormat(t *testing.T) {
	f, err := LoadFormat(FormatWeeklyDays, nil)
	require.NoError(t, err)

	got, err := Merger{Format: f}.Settings(WeeklyDaysFilename, "")

	require.NoError(t, err)
	assert.Equal(t, "format = 'weekly-days'\nfilename = '"+WeeklyDaysFilename+"'\n", string(got["report.toml"]))
}
