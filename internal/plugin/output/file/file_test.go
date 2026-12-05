package file_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/internal/plugin/output/file"
)

var report = output.Report{
	Day:     time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC),
	Path:    "logs/2026/2026-12-01.md",
	Content: []byte("# Log\n\n## Tuesday\n\n- standup\n"),
	Section: []byte("## Tuesday\n\n- standup\n"),
}

func TestPublishWritesTheReportIntoANewFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sync", "worklog")
	o, err := file.New(config.Section{"type": "file", "path": dir})
	require.NoError(t, err)

	require.NoError(t, o.Publish(t.Context(), report))

	got, err := os.ReadFile(filepath.Join(dir, "2026-12-01.md"))
	require.NoError(t, err)
	assert.Equal(t, report.Content, got)
}

func TestPublishWithoutAReportWritesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "worklog")
	o, err := file.New(config.Section{"type": "file", "path": dir})
	require.NoError(t, err)

	require.NoError(t, o.Publish(t.Context(), output.Report{Day: report.Day}))

	assert.NoDirExists(t, dir)
}

func TestBuildMakesAFileOutputUnderTheHomeFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	o, err := plugin.Build[output.Output](config.KindOutput, config.Section{"type": "file", "path": "~/worklog"})
	require.NoError(t, err)
	require.NoError(t, o.Publish(t.Context(), report))

	assert.FileExists(t, filepath.Join(home, "worklog", "2026-12-01.md"))
}

func TestPublishReplacesAnOlderCopyAndLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "2026-12-01.md"), []byte("old\n"), 0o600))
	o, err := file.New(config.Section{"type": "file", "path": dir})
	require.NoError(t, err)

	require.NoError(t, o.Publish(t.Context(), report))

	got, err := os.ReadFile(filepath.Join(dir, "2026-12-01.md"))
	require.NoError(t, err)
	assert.Equal(t, report.Content, got)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}
