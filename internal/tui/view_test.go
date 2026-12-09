package tui

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
)

// sized returns m after the terminal reports width columns.
func sized(t *testing.T, m Model, width int) Model {
	t.Helper()
	return sizedTo(t, m, width, 24)
}

// sizedTo returns m after the terminal reports width by height.
func sizedTo(t *testing.T, m Model, width, height int) Model {
	t.Helper()
	next, cmd := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return do(t, next.(Model), cmd)
}

// line returns the view's line i.
func line(view string, i int) string { return strings.Split(view, "\n")[i] }

func TestHeaderShowsTheViewAndTheDayStripWithCounts(t *testing.T) {
	f := &fake{days: map[string][]event.Event{
		"2026-11-30": {{Type: event.Note, Kind: "work", Text: "a"}, {Type: event.Note, Kind: "work", Text: "b"}},
		"2026-12-01": {{Type: event.Note, Time: at(8, 0), Kind: "work", Text: "c"}},
	}}
	m := sized(t, newModel(t, f), 80)

	head := line(m.View(), 0)
	assert.True(t, strings.HasPrefix(head, "devtrack › Today "), head)
	assert.True(t, strings.HasSuffix(head, " ‹ Mon 30 2  [Tue 01 1]"), head)
	assert.Equal(t, 80, len([]rune(head)), "the strip is right-aligned")
}

func TestTheDayStripShowsTheDayAfterOnlyBeforeToday(t *testing.T) {
	m := press(t, sized(t, newModel(t, twoEntries()), 80), key("left"))
	head := line(m.View(), 0)
	assert.True(t, strings.HasSuffix(head, "‹ Sun 29 –  [Mon 30 –]  Tue 01 2  ›"), head)

	head = line(press(t, m, key("right")).View(), 0)
	assert.True(t, strings.HasSuffix(head, " ‹ Mon 30 –  [Tue 01 2]"), head)
	assert.NotContains(t, head, "Wed 02")
}

func TestHeaderAddsTheOpenPanelAsABreadcrumb(t *testing.T) {
	tests := map[string]string{"i": "Quick add", "?": "Help", "a": "Add", "s": "Status"}
	for k, want := range tests {
		m := press(t, sized(t, newModel(t, twoEntries()), 80), key(k))
		assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Today › "+want+" "), line(m.View(), 0))
	}
	m := press(t, newModel(t, twoEntries()), key("e"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Today › Edit "), line(m.View(), 0))
}

func TestHeaderNamesTheOpenDay(t *testing.T) {
	tests := map[string]struct {
		keys []tea.KeyMsg
		want string
	}{
		"today":     {nil, "devtrack › Today "},
		"yesterday": {[]tea.KeyMsg{key("left")}, "devtrack › Yesterday "},
		"older":     {[]tea.KeyMsg{key("left"), key("left")}, "devtrack › Sun 29 "},
		"panel":     {[]tea.KeyMsg{key("left"), key("?")}, "devtrack › Yesterday › Help "},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			head := line(press(t, sized(t, newModel(t, twoEntries()), 80), tt.keys...).View(), 0)
			assert.True(t, strings.HasPrefix(head, tt.want), head)
		})
	}
}

func TestHeaderKeepsOnlyTheOpenDayWhenTheStripDoesNotFit(t *testing.T) {
	m := press(t, sized(t, newModel(t, twoEntries()), 50), key("i"))
	head := line(m.View(), 0)
	assert.Equal(t, 50, lipgloss.Width(head), head)
	assert.True(t, strings.HasPrefix(head, "devtrack › Today › Quick add "), head)
	assert.True(t, strings.HasSuffix(head, " [Tue 01 2]"), head)
	assert.NotContains(t, head, "‹", head)

	head = line(press(t, sized(t, newModel(t, twoEntries()), 50), key("left"), key("i")).View(), 0)
	assert.True(t, strings.HasPrefix(head, "devtrack › Yesterday › Quick add "), head)
	assert.True(t, strings.HasSuffix(head, " [Mon 30 –]"), head)
	assert.NotContains(t, head, "‹", head)

	head = line(press(t, sized(t, newModel(t, twoEntries()), 80), key("i")).View(), 0)
	assert.True(t, strings.HasSuffix(head, "‹ Mon 30 –  [Tue 01 2]"), "the strip fits at 80: %s", head)
}

func TestStatusLineCutsALongNoteToKeepTheReportedState(t *testing.T) {
	f := twoEntries()
	f.days["2026-12-01"][0].Text = strings.Repeat("Review the backlog ", 4)
	m := press(t, sized(t, newModel(t, f), 80), key("d"))

	got := status(m.View())
	assert.Equal(t, 80, lipgloss.Width(got), got)
	assert.True(t, strings.HasPrefix(got, `Delete "Review the backlog`), got)
	assert.True(t, strings.HasSuffix(got, "… not reported yet"), got)
}

// plain returns styles without colour.
func plain() styles { return newStyles(lipgloss.NewRenderer(io.Discard)) }

func TestSummaryCountsTheDayPerKind(t *testing.T) {
	note := func(kind, from, to string) event.Event {
		return event.Event{Type: event.Note, Kind: kind, Text: "x", TimeFrom: from, TimeTo: to}
	}
	commit := event.Event{Type: event.Commit, Subject: "x"}
	tests := []struct {
		name string
		evs  []event.Event
		want string
	}{
		{"one of each", []event.Event{note("work", "", ""), commit, note("meeting", "10:00", "11:00"), note("blocker", "", "")},
			"4 entries · ● 1 commit · ● 1h meeting · ● 1 blocker"},
		{"meetings as their total time", []event.Event{note("meeting", "09:00", "09:30"), note("meeting", "13:00", "14:15")},
			"2 entries · ● 1h45m meeting"},
		{"meetings without a time", []event.Event{note("meeting", "", ""), note("meeting", "", "")},
			"2 entries · ● 2 meetings"},
		{"plurals", []event.Event{commit, commit, {Type: event.Push}, note("next", "", ""), note("next", "", "")},
			"5 entries · ● 2 commits · ● 1 push · ● 2 next steps"},
		{"work alone", []event.Event{note("work", "", "")}, "1 entry"},
		{"none", nil, "No entries on this day."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, plain().summary(tt.evs))
		})
	}
}

func TestSummaryAndARuleFollowTheHeader(t *testing.T) {
	view := sized(t, newModel(t, twoEntries()), 80).View()
	assert.Equal(t, "2 entries · ● 1 commit", line(view, 2))
	assert.Equal(t, strings.Repeat("─", 80), line(view, 3))
}

func TestRowsShowTheKindTheSourceAndTheProject(t *testing.T) {
	f := &fake{days: map[string][]event.Event{"2026-12-01": {
		{Type: event.Note, Time: at(8, 0), Kind: "work", Text: "Review backlog", Project: "app"},
		{Type: event.Commit, Time: at(9, 30), Repo: "app", Branch: "main", Subject: "Fix login"},
		{Type: event.Note, Time: at(10, 0), Kind: "meeting", Text: "Planning", TimeFrom: "10:00", TimeTo: "11:00"},
	}}}
	view := sized(t, newModel(t, f), 80).View()

	assert.Equal(t, "▌ 08:00        ● work      Review backlog                           manual  #app", line(view, 4))
	assert.Equal(t, "  09:30        ● commit    Fix login app · main                     git     #app", line(view, 5))
	assert.Equal(t, "  10:00-11:00  ● meeting   Planning                                 manual      ", line(view, 6))
}

func TestRowsCutALongTextToTheWidth(t *testing.T) {
	f := &fake{days: map[string][]event.Event{"2026-12-01": {
		{Type: event.Note, Time: at(8, 0), Kind: "work", Text: strings.Repeat("word ", 20)},
	}}}
	row := line(sized(t, newModel(t, f), 80).View(), 4)
	assert.Equal(t, 80, len([]rune(row)), row)
	assert.Contains(t, row, "word…  manual")
}

func TestTheSelectedEntryShowsInABoxUnderTheList(t *testing.T) {
	m := sized(t, newModel(t, twoEntries()), 80)
	view := m.View()
	assert.Contains(t, view, "│ Review backlog · work · 08:00")
	assert.Contains(t, view, "│ e edit · d delete")
	assert.NotContains(t, view, "read-only")

	view = press(t, m, key("down")).View()
	assert.Contains(t, view, "│ Fix login · commit · 09:30 · #app")
	assert.Contains(t, view, "│ Commits come from Git and are read-only.")
	assert.NotContains(t, view, "│ e edit")

	assert.NotContains(t, newModel(t, &fake{days: map[string][]event.Event{}}).View(), "╭", "no box on an empty day")
}

func TestTheBoxCutsALongProjectInsteadOfWrappingIt(t *testing.T) {
	f := longNames()
	f.days["2026-12-01"][0].Text = "Review the backlog"
	view := sized(t, newModel(t, f), 60).View()

	var box []string
	for _, l := range strings.Split(view, "\n") {
		if strings.HasPrefix(l, "│ ") {
			box = append(box, l)
		}
	}
	require.NotEmpty(t, box, view)
	assert.Contains(t, box[0], "Review the backlog · work · 08:00 · #customer-porta…")
	for _, l := range box {
		assert.NotContains(t, l, "redesign", "no part of the project wraps")
	}
}

func TestTheOpenFormShowsWhenAPanelFinishesBehindIt(t *testing.T) {
	next, _ := newModel(t, twoEntries()).Update(key("s")) // the status is still being read
	m := press(t, next.(Model), key("a"))
	next, _ = m.Update(panelMsg{title: "Status", body: "Events today:       3\n"})
	m = next.(Model)

	view := m.View()
	assert.Contains(t, view, "Kind     work", "the form gets the keys, so it shows")
	assert.NotContains(t, view, "Events today")
}

// status returns the view's status line, the first after its last blank line.
func status(view string) string {
	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	for i := len(lines) - 2; i >= 0; i-- {
		if lines[i] == "" {
			return lines[i+1]
		}
	}
	return ""
}

func TestStatusLineShowsNoReportedStateForADayOlderThanAWeek(t *testing.T) {
	f := twoEntries()
	f.reported = map[string]time.Time{"2026-12-01": at(17, 2)}
	m := sized(t, newModel(t, f), 80)

	m.now = func() time.Time { return tuesday.AddDate(0, 0, 7) }
	assert.True(t, strings.HasSuffix(status(m.View()), " reported 17:02"), "7 days before today: %s", status(m.View()))

	m.now = func() time.Time { return tuesday.AddDate(0, 0, 8) }
	assert.NotContains(t, m.View(), "reported", "8 days before today")

	m = sized(t, newModel(t, twoEntries()), 80)
	m.now = func() time.Time { return tuesday.AddDate(0, 0, 8) }
	assert.NotContains(t, m.View(), "reported", "nor not reported yet")
}

func TestStatusLineSaysWhetherTheOpenDayWasReported(t *testing.T) {
	f := twoEntries()
	f.reported = map[string]time.Time{"2026-11-30": at(9, 10)}
	m := sized(t, newModel(t, f), 80)
	assert.True(t, strings.HasSuffix(status(m.View()), " not reported yet"), status(m.View()))
	assert.Equal(t, 80, len([]rune(status(m.View()))))

	m = press(t, m, key("left"))
	assert.True(t, strings.HasSuffix(status(m.View()), " reported Tue 01 09:10"), "a later day's report shows its day")

	m = press(t, m, key("right"), key("r"), key("esc"))
	assert.True(t, strings.HasSuffix(status(m.View()), " reported 17:02"), "a run reads the record again")
}

func TestStatusLineShowsTheLastOutcome(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("i")), "@ Planning 10:00-11:00 #app")
	m = press(t, m, key("enter"))
	assert.True(t, strings.HasPrefix(status(m.View()), `✓ Added "Planning"`), status(m.View()))

	m = press(t, newModel(t, twoEntries()), key("d"), key("y"))
	assert.True(t, strings.HasPrefix(status(m.View()), `✓ Deleted "Review backlog"`), status(m.View()))
}

func TestStatusLineShowsAnErrorInTheBlockerColour(t *testing.T) {
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.ANSI256)
	f := &fake{days: map[string][]event.Event{}}
	m := New(context.Background(), f.deps(), tuesday).WithRenderer(r)
	m = typeText(t, press(t, do(t, m, m.Init()), key("i")), "bad 25:00-26:00")

	m = press(t, m, key("enter"))

	assert.Contains(t, m.View(), "38;5;209mError: invalid time range")
}

// lastLines returns the view's last n lines.
func lastLines(view string, n int) []string {
	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	return lines[len(lines)-n:]
}

func TestKeyHintsAreGroupedAndWrapOnANarrowTerminal(t *testing.T) {
	m := newModel(t, twoEntries())
	assert.Equal(t, []string{"←→ day  ↑↓ select │ i quick add  a form  e edit  d delete │ p preview  r run  s status  c settings │ ? help  q quit"},
		lastLines(sized(t, m, 120).View(), 1))
	assert.Equal(t, []string{
		"←→ day  ↑↓ select │ i quick add  a form  e edit  d delete",
		"p preview  r run  s status  c settings │ ? help  q quit",
	}, lastLines(sized(t, m, 80).View(), 2))
	assert.Equal(t, []string{
		"←→ day  ↑↓ select",
		"i quick add  a form",
		"e edit  d delete",
	}, lastLines(sized(t, m, 20).View(), 6)[:3], "a group wider than the terminal wraps between keys")
}

func TestEachPanelShowsOnlyItsOwnKeys(t *testing.T) {
	tests := map[string]string{
		"i": "enter add  tab complete  ctrl+f form  esc cancel",
		"a": "tab ↑↓ field  enter save  esc cancel",
		"?": "↑↓ pgup pgdn home end scroll  esc back  q quit",
		"s": "↑↓ pgup pgdn home end scroll  esc back  q quit",
		"d": "y delete  any other key cancel",
	}
	for k, want := range tests {
		m := press(t, sized(t, newModel(t, twoEntries()), 120), key(k))
		assert.Equal(t, []string{want}, lastLines(m.View(), 1), k)
	}
}

func TestTheScrollHintsTakeNoMoreLinesAt60Columns(t *testing.T) {
	m := press(t, sized(t, newModel(t, twoEntries()), 60), key("?"))
	assert.Equal(t, []string{"", "↑↓ pgup pgdn home end scroll  esc back  q quit"}, lastLines(m.View(), 2))

	m = press(t, sized(t, newModel(t, twoEntries()), 60), key("p"))
	assert.Equal(t, []string{"↑↓ select  pgup pgdn home end scroll  r run daily", "p esc close  q quit"}, lastLines(m.View(), 2))
}

func TestTheSelectedRowHasAnAccentBarAndABackground(t *testing.T) {
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.ANSI256)
	m := New(context.Background(), twoEntries().deps(), tuesday).WithRenderer(r)
	view := do(t, m, m.Init()).View()

	assert.Contains(t, line(view, 4), "48;5;236", "the selected row")
	assert.Contains(t, line(view, 4), "38;5;214;48;5;236m▌", "the accent bar")
	assert.NotContains(t, line(view, 5), "48;5;236")
	assert.Contains(t, line(view, 5), "38;5;111m● commit")
}

// longNames is a day whose project, repo, branch and texts are all long.
func longNames() *fake {
	return &fake{days: map[string][]event.Event{"2026-12-01": {
		{ID: "n1", Type: event.Note, Time: at(8, 0), Kind: "work", Project: "customer-portal-frontend-redesign",
			Text: "Review the backlog with the whole team before the planning session starts"},
		{ID: "c1", Type: event.Commit, Time: at(9, 30), Repo: "customer-portal-frontend-redesign",
			Branch: "feature/a-very-long-branch-name", Subject: "Fix the login redirect loop on expired sessions"},
	}}, projects: []string{
		"customer-portal-frontend-redesign", "customer-portal-backend", "customer-billing-service",
		"customer-support-dashboard", "customer-onboarding",
	}}
}

// runes is s typed as one key per rune.
func runes(s string) []tea.KeyMsg {
	var keys []tea.KeyMsg
	for _, r := range s {
		keys = append(keys, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return keys
}

// screens are the keys that open each screen checked for its width.
var screens = map[string][]tea.KeyMsg{
	"list":           nil,
	"split preview":  {key("p")},
	"help":           {key("?")},
	"status":         {key("s")},
	"run":            {key("r")},
	"add form":       {key("a")},
	"edit form":      {key("e")},
	"delete confirm": {key("d")},
	"quick add": append([]tea.KeyMsg{key("i")},
		runes("! Waiting for the customer portal review with the whole team 14:00-15:00 #cu")...),
	"quick add error": append([]tea.KeyMsg{key("i")}, runes("Waiting for the customer portal review 25:00-26:00")...),
}

func TestNoLineIsWiderThanTheScreen(t *testing.T) {
	for name, keys := range screens {
		for _, width := range []int{60, 80, 100, 120} {
			view := press(t, sized(t, newModel(t, longNames()), width), keys...).View()
			for i, l := range strings.Split(view, "\n") {
				assert.LessOrEqual(t, lipgloss.Width(l), width, "%s at %d, line %d: %q", name, width, i, l)
			}
		}
	}
}

func TestALongProjectIsCutAndTheTextKeepsItsRoom(t *testing.T) {
	view := sized(t, newModel(t, longNames()), 80).View()
	assert.Contains(t, line(view, 4), "Review the backlog")
	assert.True(t, strings.HasSuffix(line(view, 4), "  manual  #customer-porta…"), line(view, 4))

	view = sized(t, newModel(t, longNames()), 60).View()
	assert.NotContains(t, line(view, 4), "manual", "no source column below 70 columns")
	assert.Contains(t, line(view, 4), "Review the")

	view = press(t, sized(t, newModel(t, longNames()), 100), key("p")).View()
	for i := 4; i < 6; i++ {
		assert.Equal(t, 48, lipgloss.Width(strings.Split(line(view, i), " │ ")[0]), "the list keeps its half: %q", line(view, i))
	}
}

// twentyEntries is a day of 20 manual entries, a quarter of an hour apart.
func twentyEntries() *fake {
	var evs []event.Event
	for i := range 20 {
		evs = append(evs, event.Event{ID: fmt.Sprint(i), Type: event.Note, Time: at(8, 0).Add(time.Duration(i) * 15 * time.Minute),
			Kind: "work", Text: fmt.Sprintf("Entry %02d", i+1)})
	}
	return &fake{days: map[string][]event.Event{"2026-12-01": evs}}
}

// selectedRow returns the number of the view's selected entry.
func selectedRow(t *testing.T, view string) string {
	t.Helper()
	for _, l := range strings.Split(view, "\n") {
		if strings.HasPrefix(l, "▌ ") {
			return strings.Fields(l)[5]
		}
	}
	require.Failf(t, "no selected row", "%s", view)
	return ""
}

func TestTheListScrollsToKeepTheSelectedRowOnAShortTerminal(t *testing.T) {
	m := sized(t, newModel(t, twentyEntries()), 80)
	fits := func(view string) {
		t.Helper()
		lines := strings.Split(view, "\n")
		require.LessOrEqual(t, len(lines), 24, view)
		assert.True(t, strings.HasPrefix(lines[0], "devtrack › Today"), "the header stays: %s", lines[0])
		assert.Equal(t, "p preview  r run  s status  c settings │ ? help  q quit", lastLines(view, 1)[0], "the hints stay")
	}

	view := m.View()
	fits(view)
	assert.Equal(t, "01", selectedRow(t, view))
	assert.Contains(t, view, "\n  ↓ 10 more\n")
	assert.NotContains(t, view, "  ↑ ")

	for i := 2; i <= 20; i++ {
		m = press(t, m, key("down"))
		view = m.View()
		fits(view)
		assert.Equal(t, fmt.Sprintf("%02d", i), selectedRow(t, view))
	}
	assert.Contains(t, view, "\n  ↑ 10 more\n")
	assert.NotContains(t, view, "  ↓ ")

	for i := 19; i >= 1; i-- {
		m = press(t, m, key("up"))
		view = m.View()
		fits(view)
		assert.Equal(t, fmt.Sprintf("%02d", i), selectedRow(t, view))
	}
	assert.Contains(t, view, "\n  ↓ 10 more\n")
	assert.NotContains(t, view, "  ↑ ")
}

func TestTheTodayViewFillsTheTerminalWithTheFooterAtTheBottom(t *testing.T) {
	for _, size := range sizes {
		width, height := size[0], size[1]
		m := sizedTo(t, newModel(t, twoEntries()), width, height)
		view := m.View()
		if !assertFrame(t, view, width, height, "\n"+m.statusLine(true)+"\n"+m.hints(listKeys)) {
			continue
		}
		assert.True(t, strings.HasPrefix(line(view, 0), "devtrack › Today"), view)
		assert.Equal(t, "", line(view, 6), "%dx%d: space under the list:\n%s", width, height, view)
		if height < 24 {
			assert.NotContains(t, view, "╭", "%dx%d: the box makes way for the list:\n%s", width, height, view)
			continue
		}
		foot := len(splitLines(m.hints(listKeys))) + 2
		assert.True(t, strings.HasPrefix(line(view, height-foot-1), "╰"), "%dx%d: the box sits above the footer:\n%s", width, height, view)
	}
}

func TestTheTodayViewLaysOutAgainOnAResize(t *testing.T) {
	m := sizedTo(t, newModel(t, twentyEntries()), 80, 50)
	m = sizedTo(t, press(t, m, key("down"), key("down"), key("down")), 60, 12)
	view := m.View()
	assertFrame(t, view, 60, 12, "\n"+m.statusLine(true)+"\n"+m.hints(listKeys))
	assert.Equal(t, "04", selectedRow(t, view))
}

// longDay is a day of n manual entries ten minutes apart, with a preview
// that has a line for each.
func longDay(n int) *fake {
	var evs []event.Event
	preview := "## Tuesday - Dec_01\n\n"
	for i := range n {
		text := fmt.Sprintf("Entry %03d", i+1)
		evs = append(evs, event.Event{ID: fmt.Sprint(i), Type: event.Note, Time: at(6, 0).Add(time.Duration(i) * 10 * time.Minute),
			Kind: "work", Text: text})
		preview += "- " + text + "\n"
	}
	return &fake{days: map[string][]event.Event{"2026-12-01": evs}, preview: preview}
}

// footFor is the footer of the screen name, open on m.
func footFor(m Model, name string) string {
	if m.settings != nil {
		return "\n" + m.settingsStatus() + "\n" + m.hints(m.settings.hints())
	}
	switch name {
	case "help", "status", "run":
		return "\n" + m.hints(panelKeys)
	case "split preview":
		return "\n" + m.statusLine(true) + "\n" + m.hints(previewKeys)
	case "add form", "edit form":
		return formFoot(m)
	case "delete confirm":
		return "\n" + m.statusLine(true) + "\n" + m.hints(deleteKeys)
	case "quick add", "quick add error":
		return "\n" + m.statusLine(true) + "\n" + m.hints(addKeys)
	}
	return "\n" + m.statusLine(true) + "\n" + m.hints(listKeys)
}

// assertSelectionShows checks that view shows the selected entry's row and,
// in the preview, its marked line; Settings and the other panels have none.
func assertSelectionShows(t *testing.T, m Model, view, at string) {
	t.Helper()
	panel := m.panel
	if m.form != nil {
		panel = "" // the list shows above the form
	}
	if m.settings != nil || (panel != "" && panel != previewTitle) {
		return
	}
	text, _ := entryText(m.events[m.sel])
	if panel == previewTitle {
		if m.mark() >= 0 {
			assert.Contains(t, view, "▌ - "+text, "%s: the marked line shows:\n%s", at, view)
		}
		if m.width() < splitWidth {
			return
		}
	}
	for _, l := range strings.Split(view, "\n") {
		if strings.HasPrefix(l, "▌ ") && strings.Contains(l, text[:9]) {
			return
		}
	}
	assert.Failf(t, "no selected row", "%s: %q\n%s", at, text, view)
}

func TestEveryViewLaysOutAgainOnAResize(t *testing.T) {
	type start struct {
		screen, name string
		m            Model
	}
	days := map[string]func() *fake{"long names": longNames, "long day": func() *fake { return longDay(100) }}
	var starts []start
	for _, size := range [][2]int{{120, 50}, {61, 13}, {200, 80}} {
		from := fmt.Sprintf("from %dx%d", size[0], size[1])
		for day, f := range days {
			for name, keys := range screens {
				m := sizedTo(t, newModel(t, f()), size[0], size[1])
				if day == "long day" {
					m = press(t, m, slices.Repeat([]tea.KeyMsg{key("down")}, 79)...) // entry 80
				}
				starts = append(starts, start{name, fmt.Sprintf("%s, %s, %s", name, day, from), press(t, m, keys...)})
			}
		}
		for name, keys := range settingsScreens {
			m := sizedTo(t, settingsModel(t, newConfig()), size[0], size[1])
			starts = append(starts, start{name, name + ", " + from, press(t, m, keys...)})
		}
	}
	for _, s := range starts {
		for _, width := range []int{60, 80, 120} {
			for height := 12; height <= 50; height++ {
				m := sizedTo(t, s.m, width, height)
				view := m.View()
				at := fmt.Sprintf("%s, to %dx%d", s.name, width, height)
				if !assertFrame(t, view, width, height, footFor(m, s.screen)) {
					t.Log(at)
					continue
				}
				assert.True(t, strings.HasPrefix(line(view, 0), "devtrack › "), "%s: the header is first:\n%s", at, view)
				assertSelectionShows(t, m, view, at)
			}
		}
	}
}
