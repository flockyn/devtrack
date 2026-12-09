package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/exp/teatest"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/test/fixtures"
)

var jakarta = time.FixedZone("WIB", 7*60*60)

// tuesday is the day the tests open on.
var tuesday = time.Date(2026, 12, 1, 15, 0, 0, 0, jakarta)

// fake records what the model asks of it and answers from its fields.
type fake struct {
	mu      sync.Mutex // guards asked and counted, which loads running at once append to
	days    map[string][]event.Event
	asked   []string // the days asked for, YYYY-MM-DD
	counted []string // the days counted, YYYY-MM-DD
	added   []string // the quick-add lines, as "YYYY-MM-DD line"
	ran     []string // the days run, YYYY-MM-DD
	removed []string // the ids of removed notes
	saved   []string // the form's entries, as "YYYY-MM-DD kind|text|from-to|project"
	edited  []string // the edits, as "id kind|text|from-to|project"
	runErr  error
	// reported is when each day was reported; a run reports its day at 17:02
	reported map[string]time.Time
	// countErr and reportedErr fail Count for a day and Reported
	countErr    map[string]error
	reportedErr error
	projects    []string // the known projects; app and shop when nil
	preview     string   // the report preview; a short fixed one when ""
}

func (f *fake) deps() Deps {
	return Deps{
		Day: func(_ context.Context, day time.Time) ([]event.Event, error) {
			d := day.Format(time.DateOnly)
			f.mu.Lock()
			defer f.mu.Unlock()
			f.asked = append(f.asked, d)
			return f.days[d], nil
		},
		Preview: func(_ context.Context, day time.Time) (string, error) {
			if f.preview != "" {
				return f.preview, nil
			}
			return "## " + day.Format("Monday - Jan_02") + "\n\n- Review backlog\n- Fix login (app, main)\n- Planning 10:00-11:00\n", nil
		},
		Run: func(_ context.Context, day time.Time) (string, error) {
			f.ran = append(f.ran, day.Format(time.DateOnly))
			if f.reported == nil {
				f.reported = map[string]time.Time{}
			}
			f.reported[day.Format(time.DateOnly)] = time.Date(day.Year(), day.Month(), day.Day(), 17, 2, 0, 0, jakarta)
			return "collect: 1 events\n", f.runErr
		},
		Status: func(context.Context, time.Time) (string, error) {
			return "Events today:       3\n", nil
		},
		Projects: func(context.Context, time.Time) ([]string, error) {
			if f.projects != nil {
				return f.projects, nil
			}
			return []string{"app", "shop"}, nil
		},
		Reported: func(context.Context) (map[string]time.Time, error) {
			if f.reportedErr != nil {
				return nil, f.reportedErr
			}
			return maps.Clone(f.reported), nil
		},
		Count: func(_ context.Context, day time.Time) (int, error) {
			d := day.Format(time.DateOnly)
			f.mu.Lock()
			defer f.mu.Unlock()
			f.counted = append(f.counted, d)
			return len(f.days[d]), f.countErr[d]
		},
		Edit: func(_ context.Context, target event.Event, e collector.Entry) error {
			f.edited = append(f.edited, fmt.Sprintf("%s %s|%s|%s-%s|%s", target.ID, e.Kind, e.Text, e.TimeFrom, e.TimeTo, e.Project))
			d := target.Time.Format(time.DateOnly)
			for i, old := range f.days[d] {
				if old.ID == target.ID {
					f.days[d][i].Kind, f.days[d][i].Text = e.Kind, e.Text
				}
			}
			return nil
		},
		Remove: func(_ context.Context, target event.Event) error {
			f.removed = append(f.removed, target.ID)
			d := target.Time.Format(time.DateOnly)
			f.days[d] = slices.DeleteFunc(f.days[d], func(e event.Event) bool { return e.ID == target.ID })
			return nil
		},
		Save: func(_ context.Context, day time.Time, e collector.Entry) error {
			d := day.Format(time.DateOnly)
			f.saved = append(f.saved, fmt.Sprintf("%s %s|%s|%s-%s|%s", d, e.Kind, e.Text, e.TimeFrom, e.TimeTo, e.Project))
			f.days[d] = append(f.days[d], event.Event{Type: event.Note, Time: day, Kind: e.Kind, Text: e.Text})
			return nil
		},
		Add: func(_ context.Context, day time.Time, line string) error {
			if strings.HasPrefix(line, "bad") {
				return errors.New("invalid time range")
			}
			d := day.Format(time.DateOnly)
			f.added = append(f.added, d+" "+line)
			f.days[d] = append(f.days[d], event.Event{Type: event.Note, Time: day, Kind: "work", Text: line})
			return nil
		},
	}
}

// newModel returns a model on tuesday over f, its first load done.
func newModel(t *testing.T, f *fake) Model {
	t.Helper()
	m := New(context.Background(), f.deps(), tuesday).WithRenderer(lipgloss.NewRenderer(io.Discard))
	m.now = func() time.Time { return tuesday }
	return do(t, m, m.Init())
}

// do runs cmd and feeds its message back to m, as the program would.
func do(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for cmd != nil {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				m = do(t, m, c)
			}
			return m
		}
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(Model)
	}
	return m
}

// press sends each key to m and runs what it returns.
func press(t *testing.T, m Model, keys ...tea.KeyMsg) Model {
	t.Helper()
	for _, k := range keys {
		next, cmd := m.Update(k)
		m = do(t, next.(Model), cmd)
	}
	return m
}

func key(s string) tea.KeyMsg {
	switch s {
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	case "ctrl+u":
		return tea.KeyMsg{Type: tea.KeyCtrlU}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	case "pgup":
		return tea.KeyMsg{Type: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyMsg{Type: tea.KeyPgDown}
	case "home":
		return tea.KeyMsg{Type: tea.KeyHome}
	case "end":
		return tea.KeyMsg{Type: tea.KeyEnd}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func at(h, m int) time.Time { return time.Date(2026, 12, 1, h, m, 0, 0, jakarta) }

func TestViewListsTheDaysEntriesInTimeOrder(t *testing.T) {
	f := &fake{days: map[string][]event.Event{"2026-12-01": {
		{Type: event.Commit, Time: at(9, 30).UTC(), Repo: "app", Branch: "main", Subject: "Fix login"},
		{Type: event.Note, Time: at(14, 0), Kind: "meeting", Text: "Planning", TimeFrom: "10:00", TimeTo: "11:00"},
		{Type: event.Note, Time: at(8, 0), Kind: "work", Text: "Review backlog", Project: "app"},
	}}}

	view := newModel(t, f).View()

	require.Contains(t, view, "[Tue 01")
	assert.Regexp(t, `(?s)08:00 +● work +Review backlog +manual +#app\n`+
		`  09:30 +● commit +Fix login app · main +git +#app\n`+
		`  10:00-11:00 +● meeting +Planning +manual +\n`, view)
}

func TestViewSaysWhenTheDayIsEmpty(t *testing.T) {
	assert.Contains(t, newModel(t, &fake{days: map[string][]event.Event{}}).View(), "No entries on this day.")
}

func TestArrowsChangeTheDay(t *testing.T) {
	f := &fake{days: map[string][]event.Event{
		"2026-11-30": {{Type: event.Note, Time: at(9, 0).AddDate(0, 0, -1), Kind: "work", Text: "Monday work"}},
	}}
	m := newModel(t, f)

	m = press(t, m, key("left"))
	assert.Contains(t, m.View(), "[Mon 30")
	assert.Contains(t, m.View(), "Monday work")

	m = press(t, m, key("right"))
	assert.Contains(t, m.View(), "[Tue 01")
	assert.NotContains(t, m.View(), "Monday work")
	assert.Equal(t, []string{"2026-12-01", "2026-11-30", "2026-12-01"}, f.asked)
}

func TestRightOnTodayStaysOnTodayAndLoadsNothing(t *testing.T) {
	f := twoEntries()
	m := newModel(t, f)
	asked, counted := slices.Clone(f.asked), slices.Clone(f.counted)

	for _, k := range []string{"right", "l"} {
		next, cmd := m.Update(key(k))
		assert.Nil(t, cmd, "%s loads nothing", k)
		m = do(t, next.(Model), cmd)
	}

	assert.Contains(t, m.View(), "[Tue 01")
	assert.Equal(t, asked, f.asked)
	assert.Equal(t, counted, f.counted)
}

func TestTheStoreIsNeverAskedForAFutureDay(t *testing.T) {
	f := twoEntries()
	m := press(t, newModel(t, f), key("left"), key("right"), key("right"))

	assert.Equal(t, []string{"2026-12-01", "2026-11-30", "2026-12-01"}, f.asked)
	assert.Equal(t, []string{"2026-11-30", "2026-11-29", "2026-12-01", "2026-11-30"}, f.counted)
	assert.Contains(t, m.View(), "[Tue 01")
}

func TestAfterMidnightTheOpenDayIsYesterdayAndTheUncountedDayAfterStaysHidden(t *testing.T) {
	f := twoEntries()
	m := sized(t, newModel(t, f), 80)
	m.now = func() time.Time { return tuesday.AddDate(0, 0, 1) }

	head := line(m.View(), 0)
	assert.True(t, strings.HasPrefix(head, "devtrack › Yesterday "), head)
	assert.True(t, strings.HasSuffix(head, " ‹ Mon 30 –  [Tue 01 2]"), head)
	assert.NotContains(t, head, "Wed 02", head)

	head = line(press(t, m, key("right")).View(), 0)
	assert.True(t, strings.HasPrefix(head, "devtrack › Today "), head)
	assert.True(t, strings.HasSuffix(head, " ‹ Tue 01 2  [Wed 02 –]"), head)
	assert.Equal(t, "2026-12-02", f.asked[len(f.asked)-1])
}

func TestAClockBehindTheOpenDayNamesItsDateAndOnlyGoesBack(t *testing.T) {
	f := twoEntries()
	m := sized(t, newModel(t, f), 80)
	m.now = func() time.Time { return tuesday.AddDate(0, 0, -1) }
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Tue 01 "), line(m.View(), 0))

	next, cmd := m.Update(key("right"))
	assert.Nil(t, cmd, "→ loads nothing")
	assert.Contains(t, next.(Model).View(), "[Tue 01")

	m = press(t, m, key("left"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Today "), line(m.View(), 0))
	assert.Contains(t, m.View(), "[Mon 30")
}

func TestAnOpenDayAfterTodayIsNeitherReadNorCounted(t *testing.T) {
	f := twoEntries()
	m := New(context.Background(), f.deps(), tuesday).WithRenderer(lipgloss.NewRenderer(io.Discard))
	m.now = func() time.Time { return tuesday.AddDate(0, 0, -1) }
	m = do(t, m, m.Init())

	assert.Empty(t, f.asked)
	assert.Empty(t, f.counted)
	assert.Contains(t, m.View(), "[Tue 01")
}

// typeText sends s to m as one key per rune.
func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m = press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func TestQuickAddAddsTheLineToTheDay(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := press(t, newModel(t, f), key("left"), key("i"))
	require.Contains(t, m.View(), "add › ")

	m = typeText(t, m, "@ Planning #app")
	m = press(t, m, key("enter"))

	assert.Equal(t, []string{"2026-11-30 @ Planning #app"}, f.added)
	assert.Contains(t, m.View(), "@ Planning #app", "the day is read again")
	assert.NotContains(t, m.View(), "add › ")
}

func TestQuickAddKeepsTheLineOnAnError(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("i")), "bad 25:00-26:00")

	m = press(t, m, key("enter"))

	assert.Empty(t, f.added)
	assert.Contains(t, m.View(), "Error: invalid time range")
	assert.Contains(t, m.View(), "add › bad 25:00-26:00")
}

func TestQuickAddEscCancels(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("i")), "q")

	m = press(t, m, key("esc"))

	assert.Empty(t, f.added)
	assert.NotContains(t, m.View(), "add › ")
}

func TestPShowsTheDaysPreviewAndEscGoesBack(t *testing.T) {
	m := press(t, newModel(t, &fake{days: map[string][]event.Event{}}), key("left"), key("p"))

	assert.Contains(t, m.View(), "Preview")
	assert.Contains(t, m.View(), "## Monday - Nov_30")
	assert.Contains(t, m.View(), "- Review backlog")

	m = press(t, m, key("esc"))
	assert.NotContains(t, m.View(), "Review backlog")
	assert.Contains(t, m.View(), "No entries on this day.")
}

func TestRRunsDailyForTheDayAndShowsItsLog(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := press(t, newModel(t, f), key("left"), key("r"))

	assert.Equal(t, []string{"2026-11-30"}, f.ran)
	assert.Contains(t, m.View(), "Daily run")
	assert.Contains(t, m.View(), "collect: 1 events\n")
}

func TestRShowsTheLogAndTheErrorOfAFailedRun(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}, runErr: errors.New("push: remote rejected")}
	m := press(t, newModel(t, f), key("r"))

	assert.Contains(t, m.View(), "collect: 1 events\n")
	assert.Contains(t, m.View(), "Error: push: remote rejected")
}

func TestSShowsTheStatus(t *testing.T) {
	m := press(t, newModel(t, &fake{days: map[string][]event.Event{}}), key("s"))

	assert.Contains(t, m.View(), "Status")
	assert.Contains(t, m.View(), "Events today:       3\n")
}

func TestQuestionMarkShowsTheKeys(t *testing.T) {
	m := press(t, newModel(t, &fake{days: map[string][]event.Event{}}), key("?"))

	assert.Contains(t, m.View(), "Help")
	assert.Contains(t, m.View(), "←/→  previous and next day; → stops at today")
	assert.Regexp(t, `a +add an entry`, m.View())
	assert.Regexp(t, `i +quick add`, m.View())
	assert.Regexp(t, `e +edit the selected entry`, m.View())
	assert.Regexp(t, `d +delete the selected entry`, m.View())
	assert.Regexp(t, `q +quit`, m.View())
}

func TestAPanelFillsTheBodyAndScrollsWhenLonger(t *testing.T) {
	first, last := "←/→  previous and next day; → stops at today", "q    quit; esc closes a panel, the form or the prompt"
	for _, size := range sizes {
		width, height := size[0], size[1]
		m := press(t, sizedTo(t, newModel(t, twoEntries()), width, height), key("?"))
		foot := "\n" + m.hints(panelKeys)
		view := m.View()
		if !assertFrame(t, view, width, height, foot) {
			continue
		}
		if height >= 24 {
			assert.Contains(t, view, last, "%dx%d: the help fits", width, height)
			continue
		}
		assert.Contains(t, view, first)
		assert.NotContains(t, view, last)
		assert.Contains(t, view, "  ↓ ", "%dx%d: says more is below", width, height)

		for _, k := range []string{"end", "home", "pgdown", "pgup", "down", "up"} {
			m = press(t, m, key(k))
			view = m.View()
			assertFrame(t, view, width, height, foot)
			switch k {
			case "end":
				assert.Contains(t, view, last, "%dx%d: end shows the last line", width, height)
				assert.Contains(t, view, "  ↑ ")
			case "home", "pgup", "up":
				assert.Contains(t, view, first, "%dx%d: %s goes back to the top", width, height, k)
			case "pgdown":
				assert.NotContains(t, view, first, "%dx%d: pgdown moves a page", width, height)
			}
		}
		assert.NotContains(t, press(t, m, key("down")).View(), first, "down scrolls a line")
	}
}

func TestALongStatusScrolls(t *testing.T) {
	var body strings.Builder
	for i := range 40 {
		fmt.Fprintf(&body, "line %02d\n", i+1)
	}
	m := sizedTo(t, newModel(t, twoEntries()), 80, 24)
	next, _ := m.Update(panelMsg{title: "Status", body: body.String()})
	m = next.(Model)
	assert.Contains(t, m.View(), "\nline 01\n")
	assert.NotContains(t, m.View(), "line 40")

	m = press(t, m, key("end"))
	assert.Contains(t, m.View(), "line 40\n")
	assert.NotContains(t, m.View(), "line 01")
}

func TestListShowsTheKeyHints(t *testing.T) {
	view := newModel(t, &fake{days: map[string][]event.Event{}}).View()
	assert.Contains(t, view, "e edit  d delete")
	assert.Contains(t, view, "? help")
}

func TestQQuitsAndCtrlCQuitsEvenWhileAdding(t *testing.T) {
	m := newModel(t, &fake{days: map[string][]event.Event{}})
	_, cmd := m.Update(key("q"))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd())

	m = press(t, m, key("i"))
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd())
}

// colorModel returns a model whose renderer writes to a true-color terminal
// with the environment env.
func colorModel(t *testing.T, env ...string) Model {
	t.Helper()
	env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
	r := lipgloss.NewRenderer(io.Discard, termenv.WithTTY(true), termenv.WithEnvironment(environ(env)))
	m := New(context.Background(), (&fake{days: map[string][]event.Event{}}).deps(), tuesday).WithRenderer(r)
	return do(t, m, m.Init())
}

// environ is a fixed environment for termenv.
type environ []string

func (e environ) Environ() []string { return e }

func (e environ) Getenv(key string) string {
	for _, kv := range e {
		if k, v, _ := strings.Cut(kv, "="); k == key {
			return v
		}
	}
	return ""
}

func TestViewIsColoredUnlessNOCOLORIsSet(t *testing.T) {
	assert.Contains(t, colorModel(t).View(), "\x1b[")
	assert.NotContains(t, colorModel(t, "NO_COLOR=1").View(), "\x1b[")
	for _, k := range []string{"", "p", "?", "i", "a"} {
		m := sizedTo(t, colorModel(t, "NO_COLOR=1"), 80, 24)
		if k != "" {
			m = press(t, m, key(k))
		}
		assert.NotContains(t, m.View(), "\x1b[", "a full screen is plain text too: %q", k)
	}
}

// assertScreen is assertScreenAt on an 80-column terminal.
func assertScreen(t *testing.T, name, want string, keys ...tea.KeyMsg) {
	t.Helper()
	assertScreenAt(t, 80, name, want, keys...)
}

// assertScreenAt runs the view on a day with entries in a test program width
// columns wide, waits for the day, sends keys and waits for want on the
// screen, then compares the final view with the golden name.
func assertScreenAt(t *testing.T, width int, name, want string, keys ...tea.KeyMsg) {
	t.Helper()
	f := &fake{days: map[string][]event.Event{"2026-12-01": {
		{Type: event.Note, Time: at(8, 0), Kind: "work", Text: "Review backlog", Project: "app"},
		{Type: event.Commit, Time: at(9, 30), Repo: "app", Branch: "main", Subject: "Fix login"},
		{Type: event.Note, Time: at(10, 0), Kind: "meeting", Text: "Planning", TimeFrom: "10:00", TimeTo: "11:00"},
		{Type: event.Note, Time: at(11, 0), Kind: "blocker", Text: "Waiting for VPN access"},
	}, "2026-11-30": {
		{Type: event.Note, Time: at(9, 0).AddDate(0, 0, -1), Kind: "work", Text: "Write the release notes"},
		{Type: event.Note, Time: at(16, 0).AddDate(0, 0, -1), Kind: "next", Text: "Tag the release"},
	}}}
	m := New(context.Background(), f.deps(), tuesday).WithRenderer(lipgloss.NewRenderer(io.Discard))
	m.now = func() time.Time { return tuesday }
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(width, 24))
	shows := func(s string) func([]byte) bool {
		return func(b []byte) bool { return strings.Contains(string(b), s) }
	}
	teatest.WaitFor(t, tm.Output(), shows("Waiting for VPN access"))
	if len(keys) > 0 {
		for _, k := range keys {
			tm.Send(k)
		}
		teatest.WaitFor(t, tm.Output(), shows(want))
	}
	require.NoError(t, tm.Quit())
	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(Model)
	require.True(t, ok)
	require.Len(t, strings.Split(final.View(), "\n"), 24, "a full screen")
	fixtures.AssertTUI(t, name, []byte(final.View()))
}

func TestScreens(t *testing.T) {
	t.Run("today", func(t *testing.T) { assertScreen(t, "today.golden.txt", "") })
	t.Run("quick add", func(t *testing.T) {
		keys := []tea.KeyMsg{key("i")}
		for _, r := range "! Waiting for review 14:00-15:00 #ap" {
			keys = append(keys, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
		assertScreen(t, "quick_add.golden.txt", "tab: app", keys...)
	})
	t.Run("quick add error", func(t *testing.T) {
		keys := []tea.KeyMsg{key("i")}
		for _, r := range "Late 25:00-26:00" {
			keys = append(keys, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
		assertScreen(t, "quick_add_error.golden.txt", "such as 09:00", keys...)
	})
	t.Run("add form", func(t *testing.T) {
		keys := []tea.KeyMsg{key("a")}
		for _, r := range "Pair on the release" {
			keys = append(keys, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
		assertScreen(t, "add_form.golden.txt", "Pair on the release", keys...)
	})
	t.Run("edit form", func(t *testing.T) {
		assertScreen(t, "edit_form.golden.txt", "Edit", key("down"), key("down"), key("e"))
	})
	t.Run("delete", func(t *testing.T) { assertScreen(t, "delete.golden.txt", "y/n", key("d")) })
	t.Run("preview", func(t *testing.T) { assertScreen(t, "preview.golden.txt", "close", key("p")) })
	t.Run("split preview", func(t *testing.T) {
		assertScreenAt(t, 120, "split_preview.golden.txt", "close", key("p"), key("down"))
	})
	t.Run("help", func(t *testing.T) { assertScreen(t, "help.golden.txt", "esc back", key("?")) })
	t.Run("selected commit", func(t *testing.T) {
		assertScreen(t, "selected_commit.golden.txt", "read-only", key("down"))
	})
	t.Run("day strip", func(t *testing.T) { assertScreen(t, "day_strip.golden.txt", "Tag the release", key("left")) })
	t.Run("older day", func(t *testing.T) {
		assertScreen(t, "older_day.golden.txt", "[Sun 29", key("left"), key("left"))
	})
}

func TestUpAndDownSelectAnEntry(t *testing.T) {
	f := &fake{days: map[string][]event.Event{"2026-12-01": {
		{Type: event.Note, Time: at(8, 0), Kind: "work", Text: "Review backlog"},
		{Type: event.Commit, Time: at(9, 30), Repo: "app", Branch: "main", Subject: "Fix login"},
	}}}
	m := newModel(t, f)
	assert.Contains(t, m.View(), "▌ 08:00")

	m = press(t, m, key("down"), key("down"))
	assert.Contains(t, m.View(), "  08:00")
	assert.Contains(t, m.View(), "▌ 09:30", "the selection stops at the last entry")

	m = press(t, m, key("k"))
	assert.Contains(t, m.View(), "▌ 08:00")
}

// twoEntries is a day with a manual entry, selected first, and a commit.
func twoEntries() *fake {
	return &fake{days: map[string][]event.Event{"2026-12-01": {
		{ID: "n1", Type: event.Note, Time: at(8, 0), Kind: "work", Text: "Review backlog"},
		{ID: "c1", Type: event.Commit, Time: at(9, 30), Repo: "app", Branch: "main", Subject: "Fix login"},
	}}}
}

func TestDDeletesTheSelectedNoteOnceConfirmed(t *testing.T) {
	f := twoEntries()
	m := press(t, newModel(t, f), key("d"))
	require.Contains(t, m.View(), `Delete "Review backlog"? y/n`)

	m = press(t, m, key("y"))

	assert.Equal(t, []string{"n1"}, f.removed)
	assert.NotContains(t, m.View(), "● work", "the day is read again")
	assert.Contains(t, m.View(), `✓ Deleted "Review backlog"`)
}

func TestDDoesNothingUnlessConfirmed(t *testing.T) {
	f := twoEntries()
	m := press(t, newModel(t, f), key("d"), key("n"))

	assert.Empty(t, f.removed)
	assert.NotContains(t, m.View(), "y/n")
	assert.Contains(t, m.View(), "Review backlog")
}

func TestYDeletesNothingWhenTheEntryIsGoneMeanwhile(t *testing.T) {
	f := twoEntries()
	m := press(t, newModel(t, f), key("d"))
	next, _ := m.Update(dayMsg{day: tuesday})
	m = next.(Model)

	assert.NotPanics(t, func() { m = press(t, m, key("y")) })
	assert.Empty(t, f.removed)
}

func TestDRefusesAGitEvent(t *testing.T) {
	f := twoEntries()
	m := press(t, newModel(t, f), key("down"), key("d"), key("y"))

	assert.Empty(t, f.removed)
	assert.Contains(t, m.View(), "Only manual entries can be deleted.")
}

func TestAFailedCountShowsAsAQuestionMark(t *testing.T) {
	f := twoEntries()
	f.countErr = map[string]error{"2026-11-30": errors.New("disk on fire")}
	head := line(sized(t, newModel(t, f), 80).View(), 0)
	assert.True(t, strings.HasSuffix(head, "‹ Mon 30 ?  [Tue 01 2]"), head)
}

func TestAFailedReportedRecordShowsAsUnknown(t *testing.T) {
	f := twoEntries()
	f.reportedErr = errors.New("bad record")
	got := status(sized(t, newModel(t, f), 80).View())
	assert.True(t, strings.HasSuffix(got, " reported ?"), got)
	assert.NotContains(t, got, "not reported yet")
}
