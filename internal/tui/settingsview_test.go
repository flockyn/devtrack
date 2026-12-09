package tui

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/exp/teatest"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// settingsScreens are the keys that open each Settings screen, from General.
var settingsScreens = map[string][]tea.KeyMsg{
	"sections":     keys(tabs(2)),
	"plugin entry": keys(tabs(6), []tea.KeyMsg{key("enter")}),
	"secret field": keys(tabs(6), []tea.KeyMsg{key("down"), key("enter"), key("enter"), key("ctrl+u")},
		runes("env:GITLAB_TOKEN")),
	"validation error": keys(tabs(5), []tea.KeyMsg{key("space"), key("ctrl+s")}),
	"unsaved changes": keys(tabs(2), []tea.KeyMsg{key("down"), key("enter"), key("ctrl+u")}, runes("17:30"),
		[]tea.KeyMsg{key("enter")}, tabs(4), []tea.KeyMsg{key("enter"), key("down"), key("enter")}, runes("env:GITLAB_TOKEN"),
		[]tea.KeyMsg{key("enter"), key("esc"), key("esc")}),
	"saved": keys(tabs(2), []tea.KeyMsg{key("down"), key("enter"), key("ctrl+u")}, runes("17:30"),
		[]tea.KeyMsg{key("enter"), key("ctrl+s")}),
	"add host":  keys(tabs(6), []tea.KeyMsg{key("a")}),
	"list edit": keys(tabs(1), []tea.KeyMsg{key("enter"), key("a")}, runes("~/work")),
}

// assertSettingsScreen runs Settings alone in a test program width columns
// wide, sends keys, waits for want and compares the view with the golden name.
func assertSettingsScreen(t *testing.T, width int, name, want string, keys ...tea.KeyMsg) {
	t.Helper()
	var d Deps
	newConfig().wire(&d)
	m := New(context.Background(), d, tuesday).WithRenderer(lipgloss.NewRenderer(io.Discard)).OnlySettings()
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(width, 30))
	shows := func(s string) func([]byte) bool {
		return func(b []byte) bool { return strings.Contains(string(b), s) }
	}
	teatest.WaitFor(t, tm.Output(), shows("Sections"))
	for _, k := range keys {
		tm.Send(k)
	}
	teatest.WaitFor(t, tm.Output(), shows(want))
	require.NoError(t, tm.Quit())
	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(Model)
	require.True(t, ok)
	require.Len(t, strings.Split(final.View(), "\n"), 30, "a full screen")
	fixtures.AssertTUI(t, name, []byte(final.View()))
}

func TestSettingsScreens(t *testing.T) {
	tests := []struct{ screen, golden, want string }{
		{"sections", "settings.golden.txt", "SCHEDULE"},
		{"plugin entry", "settings_host.golden.txt", "GITLAB"},
		{"secret field", "settings_secret.golden.txt", "is not set in this shell"},
		{"validation error", "settings_error.golden.txt", "Not saved"},
		{"unsaved changes", "settings_leave.golden.txt", "save and leave"},
		{"saved", "settings_saved.golden.txt", "run it now"},
	}
	for _, tt := range tests {
		t.Run(tt.screen, func(t *testing.T) {
			assertSettingsScreen(t, 80, tt.golden, tt.want, settingsScreens[tt.screen]...)
		})
	}
}

func TestEverySettingsScreenFillsTheTerminalWithTheFooterAtTheBottom(t *testing.T) {
	for name, keys := range settingsScreens {
		for _, size := range append(sizes, [2]int{60, 10}, [2]int{80, 16}) {
			width, height := size[0], size[1]
			m := settingsModel(t, newConfig())
			next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
			m = press(t, next.(Model), keys...)
			view := m.View()
			foot := "\n" + m.settingsStatus() + "\n" + m.hints(m.settings.hints())
			if !assertFrame(t, view, width, height, foot) {
				t.Logf("%s", name)
				continue
			}
			if m.settings.dialog != noDialog {
				continue
			}
			lines := strings.Split(view, "\n")
			for i := 2; i < height-len(splitLines(foot)); i++ {
				assert.Contains(t, lines[i], " │ ", "%s at %dx%d: the panes fill the body, line %d:\n%s", name, width, height, i, view)
			}
		}
	}
}

func TestTheDescriptionSitsAtTheBottomOfTheKeysPane(t *testing.T) {
	m := settingsModel(t, newConfig())
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	m = press(t, next.(Model), settingsScreens["sections"]...)
	view := m.View()
	lines := strings.Split(view, "\n")
	above := lines[len(lines)-len(splitLines("\n"+m.settingsStatus()+"\n"+m.hints(m.settings.hints())))-1]
	assert.Regexp(t, `^ +│ ╰─+╯$`, above, view)
	assert.Contains(t, view, "Sections")
}

func TestADialogIsCentredInTheBody(t *testing.T) {
	for _, name := range []string{"add host", "validation error", "unsaved changes", "saved"} {
		for _, height := range []int{24, 50} {
			m := settingsModel(t, newConfig())
			next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: height})
			m = press(t, next.(Model), settingsScreens[name]...)
			view := m.View()
			lines := strings.Split(view, "\n")
			top, bottom := -1, -1
			for i, l := range lines {
				if strings.Contains(l, "╭") && top < 0 {
					top = i
				}
				if strings.Contains(l, "╰") {
					bottom = i
				}
			}
			require.GreaterOrEqual(t, top, 0, "%s:\n%s", name, view)
			above := top - 2
			below := height - len(splitLines("\n"+m.settingsStatus()+"\n"+m.hints(m.settings.hints()))) - bottom - 1
			assert.InDelta(t, above, below, 1, "%s at %d: centred:\n%s", name, height, view)
			left := strings.Index(lines[top], "╭")
			assert.Greater(t, left, 0, "%s: indented:\n%s", name, view)
		}
	}
}

func TestNothingOfThePanesShowsBesideANarrowDialog(t *testing.T) {
	for _, name := range []string{"add host", "validation error", "unsaved changes", "saved"} {
		for _, width := range []int{60, 80} {
			m := settingsModel(t, newConfig())
			next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
			view := press(t, next.(Model), settingsScreens[name]...).View()
			in := false
			for _, l := range strings.Split(view, "\n") {
				r := []rune(l)
				in = in || strings.HasPrefix(string(r[min(2, len(r)):]), "╭")
				if !in {
					continue
				}
				left, right := string(r[:2]), string(r[min(len(r), width-2):])
				assert.Equal(t, "", strings.TrimSpace(left+right), "%s at %d: blank beside the box: %q\n%s", name, width, l, view)
				if strings.HasPrefix(string(r[2:]), "╰") {
					break
				}
			}
			assert.True(t, in, "%s at %d: a box:\n%s", name, width, view)
		}
	}
}

func TestSettingsFitsAShortTerminalByScrollingTheKeys(t *testing.T) {
	c := newConfig()
	c.data += "\n[[outputs]]\ntype = \"file\"\npath = \"~/a\"\n\n[[outputs]]\ntype = \"file\"\npath = \"~/b\"\n" +
		"\n[[outputs]]\ntype = \"file\"\npath = \"~/c\"\n"
	m := press(t, settingsModel(t, c), tabs(8)...)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 18})
	m = next.(Model)
	m = press(t, m, key("down"), key("down"), key("down"))
	view := m.View()
	assert.LessOrEqual(t, len(strings.Split(strings.TrimRight(view, "\n"), "\n")), 18, view)
	assert.Contains(t, rowOf(t, view, "+ add output"), "▌", "the selected row shows")
}

func TestSettingsIsPlainTextUnderNOCOLOR(t *testing.T) {
	view := func(env ...string) string {
		env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
		r := lipgloss.NewRenderer(io.Discard, termenv.WithTTY(true), termenv.WithEnvironment(environ(env)))
		var d Deps
		newConfig().wire(&d)
		m := New(context.Background(), d, tuesday).WithRenderer(r).OnlySettings()
		m = do(t, m, m.Init())
		next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
		return next.(Model).View()
	}
	assert.Contains(t, view(), "\x1b[")
	plain := view("NO_COLOR=1")
	assert.NotContains(t, plain, "\x1b[")
	assert.Len(t, strings.Split(plain, "\n"), 30, "a full screen:\n%s", plain)
}
