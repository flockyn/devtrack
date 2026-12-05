package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/tui"
	"github.com/flockyn/devtrack/test/fixtures"
)

// fakeTerminal makes the root command see a terminal on stdout and records
// whether it opened the TUI instead of running it.
func fakeTerminal(t *testing.T, terminal bool) *bool {
	t.Helper()
	opened := false
	oldTerm, oldOpen := stdoutIsTerminal, openTUI
	t.Cleanup(func() { stdoutIsTerminal, openTUI = oldTerm, oldOpen })
	stdoutIsTerminal = func(any) bool { return terminal }
	openTUI = func(*cobra.Command, string) error { opened = true; return nil }
	return &opened
}

func TestRootOpensTheTUIOnATerminal(t *testing.T) {
	opened := fakeTerminal(t, true)
	out, err := run(t, "dev")
	assert.NoError(t, err)
	assert.True(t, *opened)
	assert.Empty(t, out)
}

func TestRootPrintsHelpWithNoTUIOrWithoutATerminal(t *testing.T) {
	opened := fakeTerminal(t, true)
	out, err := run(t, "dev", "--no-tui")
	assert.NoError(t, err)
	assert.False(t, *opened)
	assert.Contains(t, out, "Usage:")

	opened = fakeTerminal(t, false)
	out, err = run(t, "dev")
	assert.NoError(t, err)
	assert.False(t, *opened)
	assert.Contains(t, out, "Usage:")
}

// testDeps returns the TUI's dependencies as the root command wires them.
func testDeps(t *testing.T) tui.Deps {
	t.Helper()
	deps, _, err := tuiDeps(NewRootCmd("dev"), "dev")
	require.NoError(t, err)
	return deps
}

var tuesday = time.Date(2026, 12, 1, 15, 0, 0, 0, jakarta)

func TestTUIAddParsesRedactsAndStoresTheLine(t *testing.T) {
	useNotes(t, "[collect.redaction]\nenabled = true\npatterns = ['(?i)customer-\\d+']\n")
	deps := testDeps(t)
	ctx := context.Background()

	require.NoError(t, deps.Add(ctx, tuesday, "@ Call Customer-42 10:00-11:00 #app"))
	assert.ErrorContains(t, deps.Add(ctx, tuesday, "Late 25:00-26:00"), "25:00-26:00")

	evs, err := deps.Day(ctx, tuesday)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, event.Note, evs[0].Type)
	assert.Equal(t, "meeting", evs[0].Kind)
	assert.Equal(t, "Call [REDACTED]", evs[0].Text)
	assert.Equal(t, "app", evs[0].Project)
	assert.Equal(t, "10:00-11:00", evs[0].When(jakarta))
	assert.Equal(t, "2026-12-01", evs[0].Time.In(jakarta).Format(time.DateOnly))
}

func TestTUIPreviewMergesTheDayWithoutTheLLM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the preview called the LLM")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	useReportFile(t, "## Tuesday - Dec_01\n\n- Called the bank\n",
		"[llm]\nprovider = 'anthropic'\napi_key = 'sk-test'\nbase_url = '"+srv.URL+"'\n")
	deps := testDeps(t)
	require.NoError(t, deps.Add(context.Background(), tuesday, "Review backlog"))

	got, err := deps.Preview(context.Background(), tuesday)

	require.NoError(t, err)
	assert.Equal(t, "## Tuesday - Dec_01\n\n- Called the bank\n\n- Review backlog\n", got)
}

func TestTUIPreviewDropsTheLinesAnEarlierRunGeneratedAsReportPreviewDoes(t *testing.T) {
	path := useReportFile(t, "## Tuesday - Dec_01\n\n- Called the bank\n\n- Old standup\n", "")
	name, err := report.RenderFilename(report.WeeklyDaysFilename, tuesday)
	require.NoError(t, err)
	repo := strings.TrimSuffix(path, filepath.FromSlash(name))
	generated := filepath.Join(repo, filepath.FromSlash(logrepo.GeneratedPath(tuesday)))
	require.NoError(t, os.MkdirAll(filepath.Dir(generated), 0o755))
	require.NoError(t, os.WriteFile(generated, []byte("- Old standup\n"), 0o600))
	deps := testDeps(t)
	require.NoError(t, deps.Add(context.Background(), tuesday, "Review backlog"))

	got, err := deps.Preview(context.Background(), tuesday)

	require.NoError(t, err)
	assert.Equal(t, "## Tuesday - Dec_01\n\n- Called the bank\n\n- Review backlog\n", got)
	want, err := run(t, "dev", "report", "preview", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestTUIRunRunsDailyForTheDayAndReturnsItsLog(t *testing.T) {
	remote := useLogRepo(t, "")
	deps := testDeps(t)
	require.NoError(t, deps.Add(context.Background(), tuesday, "Review backlog"))

	out, err := deps.Run(context.Background(), tuesday)

	require.NoError(t, err)
	assert.Contains(t, out, "collect: 1 events\n")
	assert.Contains(t, fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.jsonl"), `"text":"Review backlog"`)
}

func TestTUIStatusShowsTheStatus(t *testing.T) {
	useNotes(t, "")

	out, err := testDeps(t).Status(context.Background(), tuesday)

	require.NoError(t, err)
	assert.Contains(t, out, "Events today:")
}

func TestTUICommandsUseTheGivenConfig(t *testing.T) {
	useNotes(t, "")
	other := filepath.Join(t.TempDir(), "other.toml")
	writeConfig(t, other, "version = 1\n")
	root := NewRootCmd("dev")
	require.NoError(t, root.ParseFlags([]string{"--config", other}))
	deps, _, err := tuiDeps(root, "dev")
	require.NoError(t, err)
	require.NoError(t, os.Remove(other))

	_, err = deps.Status(context.Background(), tuesday)

	assert.ErrorContains(t, err, "no config file at "+other, "status reads the given config, not the default one")
}
