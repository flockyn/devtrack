package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

// fakeEditorEnv makes the test binary act as an editor: it appends the
// variable's value to the file named by its first argument and exits.
const fakeEditorEnv = "DEVTRACK_TEST_FAKE_EDITOR"

func TestMain(m *testing.M) {
	if text, ok := os.LookupEnv(fakeEditorEnv); ok {
		os.Exit(fakeEdit(text))
	}
	newScheduler, newService = noScheduler, noService
	os.Exit(m.Run())
}

func fakeEdit(text string) int {
	if len(os.Args) < 2 {
		return 2
	}
	f, err := os.OpenFile(os.Args[len(os.Args)-1], os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return 3
	}
	if _, err := f.WriteString(text); err != nil {
		return 4
	}
	if err := f.Close(); err != nil {
		return 5
	}
	return 0
}

// useFakeEditor makes the editor append text to the file it is given.
func useFakeEditor(t *testing.T, text string) {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	t.Setenv("VISUAL", exe)
	t.Setenv(fakeEditorEnv, text)
}

var jakarta = mustLoad("Asia/Jakarta")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// useNotes points DEVTRACK_HOME at a temporary directory with a config in
// Asia/Jakarta plus extra, and returns a store reading the same files.
func useNotes(t testing.TB, extra string) *store.Store {
	t.Helper()
	path := useHome(t)
	writeConfig(t, path, "version = 1\ntimezone = \"Asia/Jakarta\"\n"+extra)
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	return store.New(paths, jakarta)
}

func runInput(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	cmd := NewRootCmd("dev")
	var out bytes.Buffer
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func day(t *testing.T, s *store.Store, date string) []event.Event {
	t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, date, jakarta)
	require.NoError(t, err)
	evs, err := s.Day(context.Background(), d.Add(12*time.Hour))
	require.NoError(t, err)
	return evs
}

func TestAddText(t *testing.T) {
	s := useNotes(t, "")
	out, err := run(t, "dev", "add", "@ Sprint planning 10:00-11:30 #shop", "--date", "2026-12-01")
	require.NoError(t, err)

	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	e := evs[0]
	assert.Equal(t, event.Note, e.Type)
	assert.Equal(t, "meeting", e.Kind)
	assert.Equal(t, "Sprint planning", e.Text)
	assert.Equal(t, "10:00", e.TimeFrom)
	assert.Equal(t, "11:30", e.TimeTo)
	assert.Equal(t, "shop", e.Project)
	assert.True(t, time.Date(2026, 12, 1, 10, 0, 0, 0, jakarta).Equal(e.Time))
	assert.Equal(t, "Added "+e.ID[:8]+"  10:00-11:30  meeting  Sprint planning #shop\n", out)
}

func TestAddJoinsArguments(t *testing.T) {
	s := useNotes(t, "")
	_, err := run(t, "dev", "add", "Support", "QA", "--date", "2026-12-01")
	require.NoError(t, err)
	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	assert.Equal(t, "work", evs[0].Kind)
	assert.Equal(t, "Support QA", evs[0].Text)
}

func TestAddFlagsWin(t *testing.T) {
	s := useNotes(t, "")
	_, err := run(t, "dev", "add", "@ Waiting for access 10:00-11:00 #shop",
		"--kind", "blocker", "--time", "09:00-18:00", "--project", "api", "--date", "2026-12-01")
	require.NoError(t, err)
	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	assert.Equal(t, "blocker", evs[0].Kind)
	assert.Equal(t, "Waiting for access", evs[0].Text)
	assert.Equal(t, []string{"09:00", "18:00", "api"}, []string{evs[0].TimeFrom, evs[0].TimeTo, evs[0].Project})
}

func TestAddDefaultsToToday(t *testing.T) {
	s := useNotes(t, "")
	_, err := run(t, "dev", "add", "> Deploy to staging")
	require.NoError(t, err)
	evs := day(t, s, time.Now().In(jakarta).Format(time.DateOnly))
	require.Len(t, evs, 1)
	assert.Equal(t, "next", evs[0].Kind)
}

func TestAddRedactsText(t *testing.T) {
	s := useNotes(t, "[collect.redaction]\nenabled = true\npatterns = ['(?i)customer-\\d+']\n")
	out, err := run(t, "dev", "add", "Call Customer-42 about invoices", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.NotContains(t, out, "Customer-42")
	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	assert.Equal(t, "Call [REDACTED] about invoices", evs[0].Text)
}

func TestAddKeepsTextWhenRedactionDisabled(t *testing.T) {
	s := useNotes(t, "[collect.redaction]\nenabled = false\npatterns = ['(?i)customer-\\d+']\n")
	_, err := run(t, "dev", "add", "Call customer-42", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.Equal(t, "Call customer-42", day(t, s, "2026-12-01")[0].Text)
}

func TestAddWithoutConfigUsesDefaults(t *testing.T) {
	useHome(t)
	_, err := run(t, "dev", "add", "Works without a config", "--date", "2026-12-01")
	require.NoError(t, err)
	out, err := run(t, "dev", "list", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.Contains(t, out, "Works without a config")
}

func TestAddRejectsMissingConfigFlagFile(t *testing.T) {
	useHome(t)
	missing := filepath.Join(t.TempDir(), "nope.toml")
	_, err := run(t, "dev", "add", "x", "--config", missing)
	assert.EqualError(t, err, "no config file at "+missing)
}

func TestAddRejectsInvalidConfig(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, "version = 1\ntimezone = \"Nowhere/Land\"\n")
	_, err := run(t, "dev", "add", "x")
	assert.ErrorContains(t, err, "unknown time zone")
}

func TestAddErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"invalid time in text", []string{"Call 25:00-26:00"}, `invalid time range "25:00-26:00"`},
		{"no text", []string{"@ 10:00-11:00"}, "entry has no text"},
		{"unknown kind", []string{"x", "--kind", "chore"}, `--kind: unknown kind "chore"`},
		{"invalid time flag", []string{"x", "--time", "18:00-09:00"}, "--time: invalid time range"},
		{"invalid date", []string{"x", "--date", "01/12/2026"}, `invalid date "01/12/2026": use YYYY-MM-DD`},
		{"text and editor", []string{"x", "--editor"}, "give the text or --editor, not both"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := useNotes(t, "")
			_, err := run(t, "dev", append([]string{"add"}, tt.args...)...)
			assert.ErrorContains(t, err, tt.want)
			found, ferr := s.Find(context.Background(), "")
			require.NoError(t, ferr)
			assert.Empty(t, found, "nothing is written")
		})
	}
}

func TestAddReadsPipedLines(t *testing.T) {
	s := useNotes(t, "")
	in := "\xef\xbb\xbfFix flaky test\r\n\r\n# a comment\r\n@ Standup 09:00-09:15\r\n! Waiting for VPN access #shop\r\n> Release notes"
	out, err := runInput(t, in, "add", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.Equal(t, 4, strings.Count(out, "Added "))

	evs := day(t, s, "2026-12-01")
	got := map[string]string{}
	for _, e := range evs {
		got[e.Text] = e.Kind
	}
	assert.Equal(t, map[string]string{
		"Fix flaky test": "work", "Standup": "meeting", "Waiting for VPN access": "blocker", "Release notes": "next",
	}, got)
}

func TestAddPipedErrorsNameLinesAndWriteNothing(t *testing.T) {
	s := useNotes(t, "")
	_, err := runInput(t, "ok\nCall 9:00-10:00\nfine\n!\n", "add")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `line 2: invalid time range "9:00-10:00"`)
	assert.Contains(t, err.Error(), "line 4: entry has no text")
	found, ferr := s.Find(context.Background(), "")
	require.NoError(t, ferr)
	assert.Empty(t, found)
}

func TestAddEmptyInput(t *testing.T) {
	useNotes(t, "")
	_, err := runInput(t, "\n# only comments\n", "add")
	assert.EqualError(t, err, "no entries to add")
}

func TestAddEditor(t *testing.T) {
	s := useNotes(t, "")
	useFakeEditor(t, "Review backlog #shop\r\n@ Planning 10:00-11:00\n")
	out, err := runInput(t, "", "add", "--editor", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(out, "Added "))

	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 2)
	texts := []string{evs[0].Text, evs[1].Text}
	assert.ElementsMatch(t, []string{"Review backlog", "Planning"}, texts)
}

func TestAddEditorTemplateAddsNothing(t *testing.T) {
	useNotes(t, "")
	useFakeEditor(t, "")
	_, err := runInput(t, "", "add", "--editor")
	assert.EqualError(t, err, "no entries to add")
}

func TestAddEditorFailure(t *testing.T) {
	useNotes(t, "")
	t.Setenv("VISUAL", filepath.Join(t.TempDir(), "no-such-editor"))
	_, err := runInput(t, "", "add", "--editor")
	assert.ErrorContains(t, err, "no-such-editor")
}

// fakeAddForm makes stdin a terminal and records the day and the fields
// "devtrack add" opens the form with, instead of opening it.
func fakeAddForm(t *testing.T) *[]string {
	t.Helper()
	var opened []string
	oldTerm, oldOpen := stdinIsTerminal, openAddForm
	t.Cleanup(func() { stdinIsTerminal, openAddForm = oldTerm, oldOpen })
	stdinIsTerminal = func(any) bool { return true }
	openAddForm = func(_ *cobra.Command, _ *notes, e event.Event) error {
		opened = append(opened, e.Time.Format(time.DateOnly)+" "+e.Kind+"|"+e.When(jakarta)+"|"+e.Project)
		return nil
	}
	return &opened
}

func TestAddWithoutTextOnATerminalOpensTheFormFilledFromTheFlags(t *testing.T) {
	useNotes(t, "")
	opened := fakeAddForm(t)

	_, err := runInput(t, "", "add", "--date", "2026-12-01", "--kind", "meeting", "--time", "10:00-11:00", "--project", "app")

	require.NoError(t, err)
	assert.Equal(t, []string{"2026-12-01 meeting|10:00-11:00|app"}, *opened)
}

func TestAddEditorOnATerminalStillOpensTheEditor(t *testing.T) {
	s := useNotes(t, "")
	opened := fakeAddForm(t)
	useFakeEditor(t, "Review backlog\n")

	_, err := runInput(t, "", "add", "--editor", "--date", "2026-12-01")

	require.NoError(t, err)
	assert.Empty(t, *opened)
	assert.Len(t, day(t, s, "2026-12-01"), 1)
}

func TestParseLines(t *testing.T) {
	got, err := parseLines([]byte("a\n  # skip\n\n@ b\n"))
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "a", got[0].Text)
	assert.Equal(t, "meeting", got[1].Kind)
}

func TestIsTerminal(t *testing.T) {
	assert.False(t, isTerminal(strings.NewReader("x")))
	f, err := os.CreateTemp(t.TempDir(), "in")
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	assert.False(t, isTerminal(f))
}

func TestDayTime(t *testing.T) {
	now, err := dayTime("", jakarta)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), now, 2*time.Second)
	assert.Equal(t, jakarta, now.Location())

	got, err := dayTime("2026-02-28", jakarta)
	require.NoError(t, err)
	assert.Equal(t, "2026-02-28", got.Format(time.DateOnly))
	assert.Equal(t, jakarta, got.Location())

	_, err = dayTime("2026-02-30", jakarta)
	assert.EqualError(t, err, `invalid date "2026-02-30": use YYYY-MM-DD`)
}

// useArchived2025 sets up a config whose log repo holds the zip of 2025.
func useArchived2025(t *testing.T) *store.Store {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "log")
	s := useNotes(t, "[log_repo]\npath = '"+dir+"'\n")
	writeFile(t, dir, "archive/2025.zip", "zip")
	return s
}

const archived2025 = "2025 is archived in archive/2025.zip; notes for it can no longer change"

func TestAddRefusesADayOfAnArchivedYear(t *testing.T) {
	s := useArchived2025(t)

	_, err := run(t, "dev", "add", "Review backlog", "--date", "2025-12-01")

	assert.EqualError(t, err, archived2025)
	assert.Empty(t, day(t, s, "2025-12-01"))
	_, err = run(t, "dev", "add", "Plan the week", "--date", "2026-12-01")
	assert.NoError(t, err)
}
