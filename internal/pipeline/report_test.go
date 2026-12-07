package pipeline_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/test/fixtures"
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
	assert.Equal(t, "## Monday - Mar_02\n\n**✅ Done**\n\n- **standup**\n", string(got.Section))
	assert.Contains(t, string(got.Doc), "# Weekly Activity Log - W10 (Mar_02 - Mar_06)\n\n## Monday - Mar_02\n\n**✅ Done**\n\n- **standup**\n\n## Tuesday - Mar_03\n")
}

func TestReporterMergesIntoTheReportFileInTheLogRepo(t *testing.T) {
	r := newReporter(t)
	path := filepath.Join(r.Dir, "logs", "2026", "2026_W10_Mar_02-Mar_06.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("# Mine\n\n## Monday - Mar_02\n\n- Called the bank\n"), 0o600))

	got, err := r.Merge(t.Context(), report.Day{Date: day, Work: []report.Entry{{Text: "standup"}}})

	require.NoError(t, err)
	assert.Equal(t, "# Mine\n\n## Monday - Mar_02\n\n- Called the bank\n\n**✅ Done**\n\n- **standup**\n", string(got.Doc))
}

// branchDay is a day with a branch of app; with a URL it has request #7.
func branchDay(url string) report.Day {
	c := report.Change{Branch: "feat/login", State: "in progress"}
	if url != "" {
		c = report.Change{Number: 7, URL: url, State: "open, checks failed"}
	}
	return report.Day{Date: day, Tasks: []report.Task{{Repo: "app", Lines: []string{"Add login form"}, Changes: []report.Change{c}}}}
}

func TestReporterMergesADayAgainWithoutTheLinesOfTheEarlierRunGolden(t *testing.T) {
	r := newReporter(t)
	first, err := r.Merge(t.Context(), branchDay(""))
	require.NoError(t, err)
	edited := strings.Replace(string(first.Doc), "## Monday - Mar_02\n\n", "## Monday - Mar_02\n\n- Called the bank about the sandbox\n\n", 1)
	write(t, r.Dir, first.Path, edited)
	write(t, r.Dir, "events/2026/03/02.generated.md", string(first.Generated))

	got, err := r.Merge(t.Context(), branchDay("https://github.com/acme/app/pull/7"))

	require.NoError(t, err)
	fixtures.AssertReport(t, "weekly-days/merged_again_monday.golden.md", got.Section)
}

func TestReporterMergesIntoAVersion1LogRepo(t *testing.T) {
	r := newReporter(t)
	write(t, r.Dir, "logs/2026/2026_W10_Mar_02-Mar_06.md", string(fixtures.V1(t, "report.md")))
	write(t, r.Dir, "events/2026/03/02.generated.md", string(fixtures.V1(t, "generated.md")))

	got, err := r.Merge(t.Context(), branchDay("https://github.com/acme/app/pull/7"))

	require.NoError(t, err)
	assert.Equal(t, "## Monday - Mar_02\n\n- Called the bank about the sandbox\n\n**✅ Done**\n\n"+
		"- **app** · app · open, checks failed · [#7](https://github.com/acme/app/pull/7)\n    - Add login form\n", string(got.Section))
}

// write writes content to the slash-separated path rel under dir.
func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
