package cli

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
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

func TestTUIReloadAppliesASavedRedactionToTheNextNote(t *testing.T) {
	useNotes(t, "")
	deps := testDeps(t)
	ctx := context.Background()
	_, was, err := deps.Config()
	require.NoError(t, err)
	data := string(was) + "[collect.redaction]\nenabled = true\npatterns = ['(?i)customer-\\d+']\n"
	require.NoError(t, deps.SaveConfig(was, []byte(data), false))
	require.NoError(t, deps.Reload())

	require.NoError(t, deps.Add(ctx, tuesday, "Call Customer-42"))
	evs, err := deps.Day(ctx, tuesday)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, "Call [REDACTED]", evs[0].Text)
}

func TestTUISaveRedactsAndStoresTheFormsEntry(t *testing.T) {
	useNotes(t, "[collect.redaction]\nenabled = true\npatterns = ['(?i)customer-\\d+']\n")
	deps := testDeps(t)
	ctx := context.Background()

	require.NoError(t, deps.Save(ctx, tuesday, collector.Entry{
		Kind: "meeting", Text: "Call Customer-42", TimeFrom: "10:00", TimeTo: "11:00", Project: "app",
	}))

	evs, err := deps.Day(ctx, tuesday)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, "meeting", evs[0].Kind)
	assert.Equal(t, "Call [REDACTED]", evs[0].Text)
	assert.Equal(t, "app", evs[0].Project)
	assert.Equal(t, "10:00-11:00", evs[0].When(jakarta))
}

// setClock makes the TUI's clock read at.
func setClock(t *testing.T, at time.Time) {
	t.Helper()
	old := clock
	t.Cleanup(func() { clock = old })
	clock = func() time.Time { return at }
}

func TestTUISaveTimesANoteWhenItIsSaved(t *testing.T) {
	useNotes(t, "")
	opened := time.Date(2026, 12, 1, 9, 0, 0, 0, jakarta)
	setClock(t, opened)
	deps := testDeps(t)
	ctx := context.Background()
	setClock(t, time.Date(2026, 12, 1, 9, 30, 15, 500, time.UTC))

	require.NoError(t, deps.Save(ctx, opened, collector.Entry{Kind: "work", Text: "Review backlog"}))

	evs, err := deps.Day(ctx, opened)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, time.Date(2026, 12, 1, 16, 30, 15, 0, jakarta), evs[0].Time.In(jakarta))
}

func TestTUISaveTimesANoteSavedPastMidnightOnTheOpeningDayAtTheRealTime(t *testing.T) {
	useNotes(t, "")
	opened := time.Date(2026, 12, 1, 23, 50, 0, 0, jakarta)
	setClock(t, opened)
	deps := testDeps(t)
	ctx := context.Background()
	setClock(t, time.Date(2026, 12, 2, 0, 10, 0, 0, jakarta))

	require.NoError(t, deps.Save(ctx, opened, collector.Entry{Kind: "work", Text: "Review backlog"}))

	evs, err := deps.Day(ctx, opened.AddDate(0, 0, 1))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, time.Date(2026, 12, 2, 0, 10, 0, 0, jakarta), evs[0].Time.In(jakarta))
}

func TestTUISaveKeepsTheShownDayWithTheSavesTime(t *testing.T) {
	useNotes(t, "")
	setClock(t, time.Date(2026, 12, 1, 9, 0, 0, 0, jakarta))
	deps := testDeps(t)
	ctx := context.Background()
	moved := time.Date(2026, 11, 28, 9, 0, 0, 0, jakarta)
	setClock(t, time.Date(2026, 12, 1, 16, 30, 0, 0, jakarta))

	require.NoError(t, deps.Save(ctx, moved, collector.Entry{Kind: "work", Text: "Review backlog"}))

	evs, err := deps.Day(ctx, moved)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, time.Date(2026, 11, 28, 16, 30, 0, 0, jakarta), evs[0].Time.In(jakarta))
}

func TestTUISaveTimesANoteWithARangeAtItsStart(t *testing.T) {
	useNotes(t, "")
	deps := testDeps(t)
	ctx := context.Background()
	setClock(t, time.Date(2026, 12, 1, 16, 30, 0, 0, jakarta))

	require.NoError(t, deps.Save(ctx, tuesday, collector.Entry{
		Kind: "meeting", Text: "Standup", TimeFrom: "10:00", TimeTo: "10:15",
	}))

	evs, err := deps.Day(ctx, tuesday)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, time.Date(2026, 12, 1, 10, 0, 0, 0, jakarta), evs[0].Time.In(jakarta))
}

func TestTUIEditShowsOnceWithTheNewTextInListAndTheReport(t *testing.T) {
	useReportFile(t, "## Tuesday - Dec_01\n", "[collect.redaction]\nenabled = true\npatterns = ['(?i)customer-\\d+']\n")
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	s := store.New(paths, jakarta)
	deps := testDeps(t)
	ctx := context.Background()
	require.NoError(t, deps.Save(ctx, tuesday, collector.Entry{Kind: "work", Text: "Review backlog"}))
	evs, err := deps.Day(ctx, tuesday)
	require.NoError(t, err)

	require.NoError(t, deps.Edit(ctx, evs[0], collector.Entry{Kind: "work", Text: "Review Customer-7 backlog"}))

	raw, err := s.Raw(ctx, tuesday)
	require.NoError(t, err)
	require.Len(t, raw, 2, "the note stays and an update follows it")
	assert.Equal(t, event.NoteUpdated, raw[1].Type)
	assert.Equal(t, evs[0].ID, raw[1].Target)
	out, err := run(t, "dev", "list", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.Contains(t, out, "work  Review [REDACTED] backlog\n")
	assert.NotContains(t, out, "Review backlog")
	preview, err := deps.Preview(ctx, tuesday)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(preview, "Review"), preview)
	assert.Contains(t, preview, "Review [REDACTED] backlog")
}

func TestTUIEditKeepsTheNotesTimeWithTheClockElsewhere(t *testing.T) {
	useNotes(t, "")
	opened := time.Date(2026, 12, 1, 9, 0, 0, 0, jakarta)
	setClock(t, opened)
	deps := testDeps(t)
	ctx := context.Background()
	require.NoError(t, deps.Save(ctx, opened, collector.Entry{Kind: "work", Text: "Review backlog"}))
	evs, err := deps.Day(ctx, opened)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	setClock(t, time.Date(2026, 12, 1, 16, 30, 0, 0, jakarta))

	require.NoError(t, deps.Edit(ctx, evs[0], collector.Entry{Kind: "work", Text: "Review the backlog"}))

	evs, err = deps.Day(ctx, opened)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, "Review the backlog", evs[0].Text)
	assert.Equal(t, opened, evs[0].Time.In(jakarta))
}

func TestTUIRemoveAppendsNoteRemoved(t *testing.T) {
	s := useNotes(t, "")
	deps := testDeps(t)
	ctx := context.Background()
	require.NoError(t, deps.Save(ctx, tuesday, collector.Entry{Kind: "work", Text: "Lunch"}))
	evs, err := deps.Day(ctx, tuesday)
	require.NoError(t, err)

	require.NoError(t, deps.Remove(ctx, evs[0]))

	assert.Empty(t, day(t, s, "2026-12-01"))
	raw, err := s.Raw(ctx, tuesday)
	require.NoError(t, err)
	require.Len(t, raw, 2)
	assert.Equal(t, event.NoteRemoved, raw[1].Type)
}

func TestTUIProjectsAreTheAliasesAndTheReposOfRecentDays(t *testing.T) {
	s := useNotes(t, "[collect]\naliases = { '/src/shop-api' = 'shop' }\n")
	commit := func(repo string, days int) event.Event {
		return event.Event{Type: event.Commit, Time: tuesday.AddDate(0, 0, days), Repo: repo, SHA: repo}.Sealed()
	}
	note := event.Event{Type: event.Note, Time: tuesday, Kind: "work", Text: "Docs", Project: "wiki"}.Sealed()
	require.NoError(t, s.Append(context.Background(),
		commit("app", 0), commit("app", -1), commit("infra", -13), commit("old", -15), commit("later", 1), note))

	got, err := testDeps(t).Projects(context.Background(), tuesday)

	require.NoError(t, err)
	assert.Equal(t, []string{"app", "infra", "shop", "wiki"}, got)
}

func TestTUICountIsTheNumberOfTheDaysEntries(t *testing.T) {
	s := useNotes(t, "")
	note := func(text string, days int) event.Event {
		return event.Event{Type: event.Note, Time: tuesday.AddDate(0, 0, days), Kind: "work", Text: text}.Sealed()
	}
	require.NoError(t, s.Append(context.Background(), note("a", 0), note("b", 0), note("c", 1)))

	got, err := testDeps(t).Count(context.Background(), tuesday)

	require.NoError(t, err)
	assert.Equal(t, 2, got)
}

func TestTUIPreviewMergesTheDayWithoutTheLLM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the preview called the LLM")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	useReportFile(t, "## Tuesday - Dec_01\n\n- Called the bank\n",
		"[llm]\nprovider = 'anthropic'\napi_key = 'sk-test'\nbase_url = '"+srv.URL+"'\n")
	setClock(t, tuesday)
	deps := testDeps(t)
	require.NoError(t, deps.Add(context.Background(), tuesday, "Review backlog"))

	got, err := deps.Preview(context.Background(), tuesday)

	require.NoError(t, err)
	assert.Equal(t, "## Tuesday - Dec_01\n\n- Called the bank\n\n**✅ Done**\n\n- **Review backlog** · 15:00\n", got)
}

func TestTUIPreviewDropsTheLinesAnEarlierRunGeneratedAsReportPreviewDoes(t *testing.T) {
	repo, _ := useReportFile(t, "## Tuesday - Dec_01\n\n- Called the bank\n\n- Old standup\n", "")
	writeFile(t, repo, logrepo.GeneratedPath(tuesday), "- Old standup\n")
	setClock(t, tuesday)
	deps := testDeps(t)
	require.NoError(t, deps.Add(context.Background(), tuesday, "Review backlog"))

	got, err := deps.Preview(context.Background(), tuesday)

	require.NoError(t, err)
	assert.Equal(t, "## Tuesday - Dec_01\n\n- Called the bank\n\n**✅ Done**\n\n- **Review backlog** · 15:00\n", got)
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

func TestTUIReportedReadsTheDaysTheDailyRunReported(t *testing.T) {
	useLogRepo(t, "")
	deps := testDeps(t)
	got, err := deps.Reported(context.Background())
	require.NoError(t, err)
	assert.Empty(t, got)

	_, err = deps.Run(context.Background(), tuesday)
	require.NoError(t, err)

	got, err = deps.Reported(context.Background())
	require.NoError(t, err)
	assert.Contains(t, got, "2026-12-01")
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

func TestAddFormStoresAndPrintsTheEntry(t *testing.T) {
	s := useNotes(t, "[collect.redaction]\nenabled = true\npatterns = ['(?i)customer-\\d+']\n")
	cmd := NewRootCmd("dev")
	var out strings.Builder
	cmd.SetContext(context.Background())
	cmd.SetIn(strings.NewReader("Call Customer-1\r"))
	cmd.SetOut(&out)

	n, err := openNotes(cmd)
	require.NoError(t, err)
	setClock(t, tuesday)

	require.NoError(t, runAddForm(cmd, n, event.Event{Time: tuesday, Kind: "meeting"}))

	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	assert.Equal(t, "Call [REDACTED]", evs[0].Text)
	assert.Contains(t, out.String(), "Added "+evs[0].ID[:8]+"  15:00  meeting  Call [REDACTED]\n")
}

func TestAddFormTimesTheEntryWhenItIsSaved(t *testing.T) {
	s := useNotes(t, "")
	cmd := NewRootCmd("dev")
	cmd.SetContext(context.Background())
	cmd.SetIn(strings.NewReader("Review backlog\r"))
	cmd.SetOut(io.Discard)
	n, err := openNotes(cmd)
	require.NoError(t, err)
	launched := time.Date(2026, 12, 1, 9, 0, 0, 0, jakarta)
	setClock(t, time.Date(2026, 12, 1, 16, 30, 0, 0, jakarta))

	require.NoError(t, runAddForm(cmd, n, event.Event{Time: launched, Kind: "work"}))

	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	assert.Equal(t, time.Date(2026, 12, 1, 16, 30, 0, 0, jakarta), evs[0].Time.In(jakarta))
}

// storeCallRunning reports whether a goroutine is inside a call into the store.
func storeCallRunning() bool {
	buf := make([]byte, 1<<20)
	return strings.Contains(string(buf[:runtime.Stack(buf, true)]), "internal/store.(*Store)")
}

// holdStoreLock takes the store's lock until the test ends, so the TUI's
// calls into the store wait for it.
func holdStoreLock(t *testing.T) {
	t.Helper()
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(paths.State, 0o700))
	held, err := platform.Lock(context.Background(), filepath.Join(paths.State, store.LockFileName))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, held.Close()) })
}

func TestAddFormLeavesNoStoreCallRunningWhenItReturns(t *testing.T) {
	useNotes(t, "")
	holdStoreLock(t)
	cmd := NewRootCmd("dev")
	cmd.SetContext(context.Background())
	cmd.SetIn(strings.NewReader("\x03")) // ctrl+c while the suggestions wait for the lock
	cmd.SetOut(io.Discard)
	n, err := openNotes(cmd)
	require.NoError(t, err)

	require.NoError(t, runAddForm(cmd, n, event.Event{Time: tuesday, Kind: "meeting"}))

	assert.Never(t, storeCallRunning, 200*time.Millisecond, 10*time.Millisecond,
		"a store call the form started is still running after it returned")
}

func TestTUILeavesNoStoreCallRunningWhenItReturns(t *testing.T) {
	useNotes(t, "")
	holdStoreLock(t)
	cmd := NewRootCmd("dev")
	cmd.SetContext(context.Background())
	cmd.SetIn(strings.NewReader("q")) // quit while the day waits for the lock
	cmd.SetOut(io.Discard)

	require.NoError(t, runTUI(cmd, "dev"))

	assert.Never(t, storeCallRunning, 200*time.Millisecond, 10*time.Millisecond,
		"a store call the TUI started is still running after it returned")
}

func TestTUIRefusesNotesOfAnArchivedYear(t *testing.T) {
	s := useArchived2025(t)
	deps := testDeps(t)
	ctx := context.Background()
	at := time.Date(2025, 12, 1, 9, 0, 0, 0, jakarta)
	note := event.Event{Type: event.Note, Time: at, Kind: "work", Text: "Lunch"}.Sealed()
	require.NoError(t, s.Append(ctx, note))

	assert.EqualError(t, deps.Add(ctx, at, "Review backlog"), archived2025)
	assert.EqualError(t, deps.Save(ctx, at, collector.Entry{Kind: "work", Text: "Review backlog"}), archived2025)
	assert.EqualError(t, deps.Edit(ctx, note, collector.Entry{Kind: "work", Text: "Long lunch"}), archived2025)
	assert.EqualError(t, deps.Remove(ctx, note), archived2025)

	raw, err := s.Raw(ctx, at)
	require.NoError(t, err)
	require.Len(t, raw, 1, "nothing is appended")
	assert.Equal(t, note.ID, raw[0].ID)
}

func TestSettingsReadsAndSavesTheConfigFileInPlace(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, "# mine\nversion = 1\n")
	var d tui.Deps
	wireSettings(&d, NewRootCmd("dev"), "dev")

	shown, data, err := d.Config()
	require.NoError(t, err)
	assert.Equal(t, path, shown, "a path outside the home folder shows whole")
	assert.Equal(t, "# mine\nversion = 1\n", string(data))

	require.NoError(t, d.SaveConfig(data, []byte("# mine\nversion = 1\ntimezone = \"UTC\"\n"), false))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# mine\nversion = 1\ntimezone = \"UTC\"\n", string(got))
	assert.NoError(t, platform.CheckPrivateFile(path))

	assert.ErrorIs(t, d.SaveConfig(data, []byte("version = 1\n"), false), config.ErrChanged)
	require.NoError(t, d.SaveConfig(data, []byte("version = 1\n"), true))
	got, err = os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "version = 1\n", string(got))

	assert.Error(t, d.SaveConfig([]byte("version = 1\n"), []byte("version = 2\n"), false))
}

func TestSettingsRefusesAConfigOthersCanRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are Unix permissions")
	}
	path := useHome(t)
	writeConfig(t, path, "version = 1\n")
	require.NoError(t, os.Chmod(path, 0o644))
	var d tui.Deps
	wireSettings(&d, NewRootCmd("dev"), "dev")
	_, _, err := d.Config()
	assert.ErrorContains(t, err, "chmod 600")
}

func TestShownPathStartsWithATildeInTheHomeFolder(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	assert.Equal(t, "~/.config/devtrack/config", shownPath(filepath.Join(home, ".config", "devtrack", "config")))
	assert.Equal(t, "/etc/devtrack", shownPath("/etc/devtrack"))
}

func TestTheTUIWiresSettings(t *testing.T) {
	useNotes(t, "")
	deps := testDeps(t)
	assert.NotNil(t, deps.Config)
	assert.NotNil(t, deps.SaveConfig)
	assert.NotNil(t, deps.Install)
	assert.NotNil(t, deps.LookupEnv)
	assert.NotNil(t, deps.Reload)
	var calls inFlight
	wrapped := calls.wrap(deps)
	_, data, err := wrapped.Config()
	require.NoError(t, err)
	assert.Contains(t, string(data), "version = 1")
	assert.NoError(t, wrapped.Reload())
}
