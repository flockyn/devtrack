package tui

import (
	"context"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"

	"github.com/flockyn/devtrack/internal/event"
)

func TestSegmentsMarkWhatTheParserRecognises(t *testing.T) {
	tests := []struct {
		line string
		want []segment
	}{
		{"! Waiting for review 14:00-15:00 #app", []segment{
			{"!", "blocker"}, {" Waiting for review ", ""}, {"14:00-15:00", roleTime}, {" ", ""}, {"#app", roleProject},
		}},
		{"@standup 09:00-09:15", []segment{{"@", "meeting"}, {"standup ", ""}, {"09:00-09:15", roleTime}}},
		{"> Ship it #ap", []segment{{">", "next"}, {" Ship it ", ""}, {"#ap", roleProject}}},
		{"Review #12 backlog", []segment{{"Review #12 backlog", ""}}},
		{"Fix #123", []segment{{"Fix #123", ""}}},
		{"Late 25:00-26:00", []segment{{"Late 25:00-26:00", ""}}},
		{"#app", []segment{{"#app", ""}}},
		{"", nil},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			assert.Equal(t, tt.want, segments(tt.line))
		})
	}
}

func TestTheParsePanelShowsWhatTheAddWillStore(t *testing.T) {
	m := typeText(t, press(t, newModel(t, twoEntries()), key("i")), "! Waiting for review 14:00-15:30 #ap")
	view := m.View()

	assert.Regexp(t, `\nkind +blocker from ! +│ prefixes\n`, view)
	assert.Regexp(t, `\ntext +Waiting for review +│ @ meeting  ! blocker  > next step\n`, view)
	assert.Regexp(t, `\ntime +14:00-15:30 1h30m +│ projects\n`, view)
	assert.Regexp(t, `\nproject +ap  tab: app +│ app\n`, view)
}

func TestTheParsePanelShowsTheParsersError(t *testing.T) {
	m := typeText(t, press(t, newModel(t, twoEntries()), key("i")), "Late 25:00-26:00")
	assert.Regexp(t, `\nerror +invalid time range "25:00-26:00"`, m.View())
}

func TestTheParsePanelListsAllProjectsUntilOneIsTyped(t *testing.T) {
	m := typeText(t, press(t, newModel(t, twoEntries()), key("i")), "Review")
	assert.Regexp(t, `\nproject +– +│ app  shop\n`, m.View())
}

func TestTabCompletesTheTypedProject(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("i")), "Review #sh")

	m = press(t, m, key("tab"))
	assert.Contains(t, m.View(), "add › Review #shop ")

	m = press(t, typeText(t, press(t, m, key("tab")), " x"), key("tab"))
	assert.Contains(t, m.View(), "add › Review #shop x ", "tab does nothing without a #project")

	press(t, m, key("enter"))
	assert.Equal(t, []string{"2026-12-01 Review #shop x"}, f.added)
}

// ctrlF opens the typed entry in the form.
var ctrlF = tea.KeyMsg{Type: tea.KeyCtrlF}

func TestCtrlFOpensTheTypedEntryInTheForm(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("i")), "@ Planning 10:00-11:00 #app")

	m = press(t, m, ctrlF)
	view := m.View()
	assert.Contains(t, view, "Kind     meeting")
	assert.Contains(t, view, "Text     Planning")
	assert.Contains(t, view, "Time     10:00-11:00")
	assert.Contains(t, view, "Project  app")
	assert.NotContains(t, view, "add ›")

	press(t, m, key("enter"))
	assert.Equal(t, []string{"2026-12-01 meeting|Planning|10:00-11:00|app"}, f.saved)
	assert.Empty(t, f.added)
}

func TestEscInTheFormFromCtrlFReturnsToTheTypedLine(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("i")), "@ Planning 10:00-11:00 #app")

	m = press(t, m, ctrlF, key("esc"))
	view := m.View()
	assert.Contains(t, view, "add › @ Planning 10:00-11:00 #app \n")
	assert.NotContains(t, view, "Kind     ")

	press(t, m, key("enter"))
	assert.Equal(t, []string{"2026-12-01 @ Planning 10:00-11:00 #app"}, f.added)

	m = press(t, m, ctrlF, key("enter"), key("a"), key("esc"))
	assert.NotContains(t, m.View(), "add ›", "a form opened from the list goes back to the list")
}

func TestCtrlFKeepsALineTheParserRefusesAsText(t *testing.T) {
	m := typeText(t, press(t, newModel(t, twoEntries()), key("i")), "Late 25:00-26:00")

	view := press(t, m, ctrlF).View()

	assert.Contains(t, view, "Kind     work")
	assert.Contains(t, view, "Text     Late 25:00-26:00")
}

func TestTheTypedEntryShowsAsADimmedRowAtItsPlace(t *testing.T) {
	m := typeText(t, press(t, sized(t, newModel(t, twoEntries()), 80), key("i")), "@ Standup 09:00-09:15")
	view := m.View()

	assert.Equal(t, "▌ 08:00        ● work      Review backlog                           manual      ", line(view, 4))
	assert.Equal(t, "  09:00-09:15  ● meeting   Standup                                  new         ", line(view, 5))
	assert.Equal(t, "  09:30        ● commit    Fix login app · main                     git     #app", line(view, 6))

	colour := typeText(t, press(t, colourModel(t), key("i")), "@ Standup 09:00-09:15")
	assert.Contains(t, line(colour.View(), 5), "38;5;245m● meeting", "the row is dimmed")

	m = typeText(t, press(t, newModel(t, twoEntries()), key("i")), "Late 25:00-26:00")
	assert.NotContains(t, m.View(), " new ", "no row for a line the parser refuses")
}

// colourModel returns a model on twoEntries rendered for a 256-colour terminal.
func colourModel(t *testing.T) Model {
	t.Helper()
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.ANSI256)
	m := New(context.Background(), twoEntries().deps(), tuesday).WithRenderer(r)
	return do(t, m, m.Init())
}

func TestThePromptColoursWhatItRecognises(t *testing.T) {
	m := typeText(t, press(t, colourModel(t), key("i")), "! Waiting 14:00-15:00 #app")
	view := m.View()

	assert.Contains(t, view, "38;5;209m!")
	assert.Contains(t, view, "38;5;111m14:00-15:00")
	assert.Contains(t, view, "38;5;214m#app")

	m = typeText(t, press(t, newModel(t, twoEntries()), key("i")), "! Waiting 14:00-15:00 #app")
	assert.Contains(t, m.View(), "\nadd › ! Waiting 14:00-15:00 #app \n", "plain under NO_COLOR, the cursor at the end")
}

func TestThePromptScrollsToKeepTheCursorInView(t *testing.T) {
	m := press(t, sized(t, newModel(t, twoEntries()), 60), key("i"))
	typed := "Review the backlog with the whole team before the planning session starts"
	m = typeText(t, m, typed)

	prompt := reportRow(t, m.View(), "add › ")
	assert.Equal(t, 60, lipgloss.Width(prompt), prompt)
	assert.True(t, strings.HasSuffix(prompt, "planning session starts "), "the end and the cursor show: %q", prompt)

	m = press(t, m, tea.KeyMsg{Type: tea.KeyHome})
	prompt = reportRow(t, m.View(), "add › ")
	assert.True(t, strings.HasPrefix(prompt, "add › Review the backlog"), "the start shows: %q", prompt)
	assert.LessOrEqual(t, lipgloss.Width(prompt), 60, prompt)
}

func TestTabFillsOnlyWhatTheMatchingProjectsShare(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}, projects: []string{"app", "app-web", "shop"}}
	m := typeText(t, press(t, newModel(t, f), key("i")), "Review #a")

	m = press(t, m, key("tab"))
	assert.Contains(t, m.View(), "add › Review #app \n", "the shared prefix")

	m = press(t, m, key("tab"))
	assert.Contains(t, m.View(), "add › Review #app \n", "app is a project: no completion to app-web")
	assert.NotContains(t, m.View(), "tab: ")
}

func TestTabCompletesAProjectBeforeTheTimeRange(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("i")), "Review #sh 09:00-10:00")
	assert.Contains(t, m.View(), "tab: shop")

	m = press(t, m, key("tab"))
	assert.Contains(t, m.View(), "add › Review #shop 09:00-10:00")
}

func TestThePromptSitsAboveTheFooterAndTheListKeepsTheSelection(t *testing.T) {
	for _, size := range sizes {
		width, height := size[0], size[1]
		m := sizedTo(t, newModel(t, twentyEntries()), width, height)
		for range 15 {
			m = press(t, m, key("down"))
		}
		m = typeText(t, press(t, m, key("i")), "> Ship it")
		view := m.View()
		foot := "\n" + m.statusLine(true) + "\n" + m.hints(addKeys)
		if !assertFrame(t, view, width, height, foot) {
			continue
		}
		assert.Equal(t, "16", selectedRow(t, view), "%dx%d:\n%s", width, height, view)
		above := strings.Split(view, "\n")[:height-len(splitLines(foot))]
		if height < 24 {
			assert.True(t, strings.HasPrefix(above[len(above)-1], "add › > Ship it"), "%dx%d: the prompt is last:\n%s", width, height, view)
			continue
		}
		panel := splitLines(m.parsePanel())
		assert.Equal(t, panel, above[len(above)-len(panel):], "%dx%d: the parse panel is last:\n%s", width, height, view)
	}
}
