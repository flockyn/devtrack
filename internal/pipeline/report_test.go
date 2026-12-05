package pipeline_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/report"
)

// newReporter returns a reporter without an LLM over a new log repo dir.
func newReporter(t *testing.T) pipeline.Reporter {
	t.Helper()
	f, err := report.LoadFormat(report.FormatWeeklyDays, nil)
	require.NoError(t, err)
	return pipeline.Reporter{Merger: report.Merger{Format: f}, Dir: t.TempDir(), Filename: report.WeeklyDaysFilename}
}

func TestReporterStartsAMissingReportFile(t *testing.T) {
	r := newReporter(t)

	got, err := r.Merge(t.Context(), report.Day{Date: day, Work: []report.Entry{{Text: "standup"}}})

	require.NoError(t, err)
	assert.Equal(t, "logs/2026/2026_W10_Mar_02-Mar_06.md", got.Path)
	assert.Equal(t, "## Monday - Mar_02\n\n- standup\n", string(got.Section))
	assert.Contains(t, string(got.Doc), "# Weekly Activity Log - W10 (Mar_02 - Mar_06)\n\n## Monday - Mar_02\n\n- standup\n\n## Tuesday - Mar_03\n")
}

func TestReporterMergesIntoTheReportFileInTheLogRepo(t *testing.T) {
	r := newReporter(t)
	path := filepath.Join(r.Dir, "logs", "2026", "2026_W10_Mar_02-Mar_06.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("# Mine\n\n## Monday - Mar_02\n\n- Called the bank\n"), 0o600))

	got, err := r.Merge(t.Context(), report.Day{Date: day, Work: []report.Entry{{Text: "standup"}}})

	require.NoError(t, err)
	assert.Equal(t, "# Mine\n\n## Monday - Mar_02\n\n- Called the bank\n\n- standup\n", string(got.Doc))
}
