package tui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
)

// settingsConfig is the config file the Settings tests open.
const settingsConfig = `# Edited by hand.
version  = 1
timezone = "Europe/Berlin"
identities = ["you@example.com"]

[collect]
roots = ["~/code"]

[collect.aliases]
"~/code/shop-api" = "shop"

[schedule]
time = "17:00"

[log_repo]
path   = "~/worklog"
remote = "git@example.com:you/worklog.git"

[[hosts]]
type  = "gitlab"
url   = "https://gitlab.example.com"
token = "glpat-literal-secret"

[[hosts]]
type  = "github"
token = "env:DEVTRACK_TEST_GH"

[llm]
provider = "anthropic"
api_key  = "env:DEVTRACK_TEST_LLM"
`

// configFake is a config file for Settings: it records saves and installs.
type configFake struct {
	data     string
	saved    []string // the text of each save
	forced   []bool   // whether each save overwrote
	saveErr  []error  // the errors of the next saves, in order
	installs int
	reloads  int
	// reloadErr is what Reload returns.
	reloadErr error
	env       map[string]string
}

func (c *configFake) wire(d *Deps) {
	d.Config = func() (string, []byte, error) { return "~/.config/devtrack/config", []byte(c.data), nil }
	d.SaveConfig = func(was, data []byte, force bool) error {
		if len(c.saveErr) > 0 {
			err := c.saveErr[0]
			c.saveErr = c.saveErr[1:]
			return err
		}
		c.saved, c.forced = append(c.saved, string(data)), append(c.forced, force)
		c.data = string(data)
		return nil
	}
	d.Install = func(context.Context) (string, error) {
		c.installs++
		return "Scheduled devtrack daily.\n", nil
	}
	d.LookupEnv = func(name string) (string, bool) {
		v, ok := c.env[name]
		return v, ok
	}
	d.Reload = func() error {
		c.reloads++
		return c.reloadErr
	}
}

// settingsModel returns Settings alone over c, 80 columns wide, loaded.
func settingsModel(t *testing.T, c *configFake) Model {
	t.Helper()
	var d Deps
	c.wire(&d)
	m := New(context.Background(), d, tuesday).WithRenderer(lipgloss.NewRenderer(io.Discard)).OnlySettings()
	m = do(t, m, m.Init())
	return sized(t, m, 80)
}

func newConfig() *configFake { return &configFake{data: settingsConfig, env: map[string]string{}} }

// tabs presses tab n times.
func tabs(n int) []tea.KeyMsg {
	keys := make([]tea.KeyMsg, n)
	for i := range keys {
		keys[i] = key("tab")
	}
	return keys
}

// rowOf returns the view's line that starts, after the sections pane, with label.
func rowOf(t *testing.T, view, label string) string {
	t.Helper()
	for _, l := range strings.Split(view, "\n") {
		if _, right, ok := strings.Cut(l, "│ "); ok && (strings.HasPrefix(strings.TrimLeft(right, "▌ "), label+" ") || strings.TrimSpace(strings.TrimLeft(right, "▌ ")) == label) {
			return strings.TrimRight(right, " ")
		}
	}
	require.Failf(t, "no row", "%s in\n%s", label, view)
	return ""
}

func TestCOpensSettingsFromTodayAndEscGoesBack(t *testing.T) {
	c := newConfig()
	f := twoEntries()
	d := f.deps()
	c.wire(&d)
	m := New(context.Background(), d, tuesday).WithRenderer(lipgloss.NewRenderer(io.Discard))
	m.now = func() time.Time { return tuesday }
	m = sized(t, do(t, m, m.Init()), 80)

	m = press(t, m, key("c"))
	head := line(m.View(), 0)
	assert.True(t, strings.HasPrefix(head, "devtrack › Settings › General "), head)
	assert.True(t, strings.HasSuffix(head, "~/.config/devtrack/config"), head)

	m = press(t, m, key("esc"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Today"), line(m.View(), 0))
	assert.Contains(t, m.View(), "c settings")
}

func TestOnlySettingsQuitsOnEsc(t *testing.T) {
	m := settingsModel(t, newConfig())
	_, cmd := m.Update(key("esc"))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd())
}

func TestSettingsListsTheSectionsAndTheSelectedSectionsKeys(t *testing.T) {
	m := settingsModel(t, newConfig())
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	m = next.(Model)
	view := m.View()
	for _, name := range []string{"General", "Collect", "Schedule", "Log repo", "Report", "Pipeline", "Code hosts 2",
		"LLM anthropic", "Outputs", "Archive", "Diffs"} {
		assert.Contains(t, view, name)
	}
	assert.Equal(t, "▌ timezone    Europe/Berlin", rowOf(t, view, "timezone"))
	assert.Contains(t, view, "IANA time zone for day and week boundaries")

	m = press(t, m, tabs(2)...)
	view = m.View()
	assert.True(t, strings.HasPrefix(line(view, 0), "devtrack › Settings › Schedule "))
	assert.Equal(t, "▌ days           [mon] [tue] [wed] [thu] [fri] sat sun", rowOf(t, view, "days"))
	assert.Equal(t, "  time           17:00", rowOf(t, view, "time"))
	assert.Equal(t, "  wait_deadline  19:00  default", rowOf(t, view, "wait_deadline"))

	m = press(t, m, key("shift+tab"), key("shift+tab"), key("shift+tab"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Settings › Diffs "), "tab wraps around")
}

func TestAddingAHostAsksForItsRequiredKeys(t *testing.T) {
	m := section(t, newConfig(), 6)
	m = press(t, m, key("a"))
	assert.Contains(t, m.View(), "Add a host of kind:")
	m = press(t, m, key("right"), key("enter"))
	view := m.View()
	assert.True(t, strings.HasPrefix(line(view, 0), "devtrack › Settings › Code hosts › gitlab "), line(view, 0))
	assert.Contains(t, view, "enter set  esc cancel", "the url is asked for")

	m = press(t, m, keys(runes("https://git.example.com"), []tea.KeyMsg{key("enter")})...)
	assert.Contains(t, m.View(), "enter set  esc keep current", "then the token")
	m = press(t, m, keys(runes("env:GL_TOKEN"), []tea.KeyMsg{key("enter")})...)

	assert.Equal(t, map[string]any{"type": "gitlab", "url": "https://git.example.com", "token": "env:GL_TOKEN"},
		value(t, m, "hosts[2]"))
	assert.Contains(t, string(m.settings.doc.Bytes()),
		"token = \"env:DEVTRACK_TEST_GH\"\n\n[[hosts]]\ntype = \"gitlab\"\nurl = \"https://git.example.com\"\ntoken = \"env:GL_TOKEN\"\n\n[llm]")
	assert.Contains(t, status(m.View()), "✓ valid")
}

func TestARequiredKeyLeftOutIsAProblem(t *testing.T) {
	m := section(t, newConfig(), 8)
	m = press(t, m, key("a"), key("enter"), key("esc"))
	view := m.View()
	assert.True(t, strings.HasPrefix(line(view, 0), "devtrack › Settings › Outputs › file "), line(view, 0))
	assert.Contains(t, view, "path *")
	assert.Contains(t, view, "✗ missing; this key is required")
	assert.Contains(t, status(view), "✗ 1 problem")
}

func TestAnEntryIsOpenedAndRemoved(t *testing.T) {
	m := section(t, newConfig(), 6)
	m = press(t, m, key("down"), key("enter"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Settings › Code hosts › github "))
	m = press(t, m, key("esc"))
	assert.Contains(t, rowOf(t, m.View(), "github"), "▌", "esc goes back to the entry's row")

	m = press(t, m, key("D"))
	assert.Equal(t, 1, m.settings.doc.Entries("hosts"))
	assert.NotContains(t, m.View(), "github")
	assert.Contains(t, m.View(), "Code hosts 1 ●")
}

func TestTheLLMsProviderCanBeChangedOrRemoved(t *testing.T) {
	m := section(t, newConfig(), 7)
	assert.Equal(t, "▌ provider   [anthropic] ollama openai", rowOf(t, m.View(), "provider"))
	m = press(t, m, key("space"), key("space"))
	assert.Equal(t, "openai", value(t, m, "llm.provider"))
	assert.Equal(t, "env:DEVTRACK_TEST_LLM", value(t, m, "llm.api_key"), "the keys it shares stay")

	m = press(t, m, key("down"), key("D"))
	assert.Equal(t, "openai", value(t, m, "llm.provider"), "D works only on the provider row")
	assert.Contains(t, status(m.View()), "D on the provider row removes the LLM")
	assert.NotContains(t, m.View(), "D remove")

	m = press(t, m, key("up"))
	assert.Contains(t, m.View(), "D remove")
	m = press(t, m, key("D"))
	_, set := m.settings.doc.Value("llm")
	assert.False(t, set)
	assert.Equal(t, "▌ provider  not set ●", rowOf(t, m.View(), "provider"))
	m = press(t, m, key("space"))
	assert.Equal(t, "anthropic", value(t, m, "llm.provider"), "space picks one again")
	assert.Contains(t, m.View(), "✗ missing; this key is required")
}

func TestADiffOverrideIsAddedWithItsMode(t *testing.T) {
	m := section(t, newConfig(), 10)
	m = press(t, m, key("a"))
	assert.Equal(t, map[string]any{"mode": "off"}, value(t, m, "diffs.override[0]"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Settings › Diffs › override "))
	assert.Contains(t, m.View(), "✗ set path or host")
}

// secret is the literal token of the settings config's first host.
const secret = "glpat-literal-secret"

func TestAURLsPasswordIsMaskedWhileTyping(t *testing.T) {
	m := section(t, newConfig(), 5)
	m = press(t, m, key("down"), key("enter"))
	m = press(t, m, runes("https://me:hunter2@n8n.example.com/x")...)
	assert.NotContains(t, m.View(), "hunter2")
	assert.Contains(t, m.View(), "https://me:*******@n8n.example.com/x")
	m = press(t, m, key("enter"))
	assert.Equal(t, "https://me:hunter2@n8n.example.com/x", value(t, m, "pipeline.remote.webhook"))

	m = press(t, m, key("enter"), key("ctrl+u"))
	m = press(t, m, runes("https://tok3n@n8n.example.com/x")...)
	assert.NotContains(t, m.View(), "tok3n", "a user without a password is often a token")
	assert.Contains(t, m.View(), "https://*****@n8n.example.com/x")
}

func TestSecretsAreNeverShown(t *testing.T) {
	m := sizedTo(t, section(t, newConfig(), 6), 120, 50)
	m = press(t, m, key("enter"), key("down"))
	assert.Equal(t, "▌ token *       ********", rowOf(t, m.View(), "token *"))
	assert.NotContains(t, m.View(), secret)

	m = press(t, m, key("enter"))
	assert.NotContains(t, m.View(), secret, "the input starts empty")
	assert.Contains(t, m.View(), "env:NAME to read it from the environment")
	m = press(t, m, runes("glpat-new")...)
	assert.NotContains(t, m.View(), "glpat-new", "a typed secret is hidden")
	m = press(t, m, key("enter"), key("esc"), key("esc"))
	assert.Contains(t, m.View(), "hosts[0].token  ******** → ********")
	assert.NotContains(t, m.View(), "glpat")
}

func TestAnEnvReferenceToAnUnsetVariableIsFlagged(t *testing.T) {
	c := newConfig()
	m := section(t, c, 6)
	m = press(t, m, key("down"), key("enter"))
	assert.Contains(t, m.View(), "! DEVTRACK_TEST_GH is not set in this shell")

	m = press(t, m, key("enter"), key("ctrl+u"))
	m = press(t, m, runes("env:HOME_TOKEN")...)
	assert.Contains(t, m.View(), "env:HOME_TOKEN", "a reference shows as typed")
	assert.Contains(t, m.View(), "✗ HOME_TOKEN is not set in this shell")

	c.env["HOME_TOKEN"] = "x"
	m = press(t, m, key("backspace"), key("N"))
	assert.Contains(t, m.View(), "✓ HOME_TOKEN is set in this shell")
}

// setTime returns Settings over c with schedule.time typed as hhmm.
func setTime(t *testing.T, c *configFake, hhmm string) Model {
	t.Helper()
	m := section(t, c, 2)
	return press(t, m, keys([]tea.KeyMsg{key("down"), key("enter"), key("ctrl+u")}, runes(hhmm), []tea.KeyMsg{key("enter")})...)
}

func TestCtrlSSavesOnlyTheChangedValue(t *testing.T) {
	c := newConfig()
	m := press(t, setTime(t, c, "17:30"), key("ctrl+s"))
	require.Len(t, c.saved, 1)
	assert.Equal(t, strings.Replace(settingsConfig, `time = "17:00"`, `time = "17:30"`, 1), c.saved[0])
	assert.Equal(t, []bool{false}, c.forced)
	view := m.View()
	assert.Contains(t, view, "✓ Saved 1 change")
	assert.Contains(t, view, "Written to ~/.config/devtrack/config.")
	assert.NotContains(t, view, "unsaved")
	assert.Equal(t, "▌ time           17:30", rowOf(t, view, "time"), "no longer marked")
}

func TestASaveReloadsTheConfigForTheTodayView(t *testing.T) {
	c := newConfig()
	c.saveErr = []error{errors.New("disk full")}
	m := press(t, setTime(t, c, "17:30"), key("ctrl+s"))
	assert.Zero(t, c.reloads, "a failed save reloads nothing")

	m = press(t, m, key("ctrl+s"))
	require.Len(t, c.saved, 1)
	assert.Equal(t, 1, c.reloads)

	c.reloadErr = errors.New("bad zone")
	m = press(t, m, key("n"), key("down"), key("enter"), key("ctrl+u"))
	m = press(t, m, keys(runes("19:00"), []tea.KeyMsg{key("enter"), key("ctrl+s")})...)
	assert.Contains(t, status(m.View()), "bad zone")
}

func TestCtrlSIsIgnoredWhileASaveRuns(t *testing.T) {
	c := newConfig()
	m := press(t, section(t, c, 3), key("enter"), key("ctrl+u"))
	m = press(t, m, keys(runes("~/log"), []tea.KeyMsg{key("enter")})...)
	next, first := m.Update(key("ctrl+s"))
	require.NotNil(t, first)
	next, second := next.(Model).Update(key("ctrl+s"))
	assert.Nil(t, second, "a second save waits for the first")
	m = do(t, next.(Model), first)
	require.Len(t, c.saved, 1)

	m = press(t, m, key("ctrl+s"))
	assert.Contains(t, status(m.View()), "Nothing to save.", "and saving works again after")
}

func TestCtrlSInATextInputSetsItThenSaves(t *testing.T) {
	c := newConfig()
	m := section(t, c, 2)
	m = press(t, m, keys([]tea.KeyMsg{key("down"), key("enter"), key("ctrl+u")}, runes("17:30"), []tea.KeyMsg{key("ctrl+s")})...)
	require.Len(t, c.saved, 1)
	assert.Contains(t, c.saved[0], `time = "17:30"`)
	assert.Nil(t, m.settings.edit, "the input is closed")
}

func TestSaveIsRefusedWhileTheConfigHasProblems(t *testing.T) {
	c := newConfig()
	m := press(t, sizedTo(t, section(t, c, 5), 120, 50), key("space"), key("ctrl+s"))
	assert.Empty(t, c.saved)
	view := m.View()
	assert.Contains(t, view, "Not saved: 1 problem")
	assert.Contains(t, view, "pipeline.remote.webhook: missing; remote mode needs a webhook")
	assert.Contains(t, view, "The file on disk is unchanged.")
	assert.Contains(t, view, "Pipeline ● ✗ 1")
	assert.Contains(t, rowOf(t, view, "remote.webhook"), "not set")
	assert.Contains(t, view, "✗ missing; remote mode needs a webhook")

	m = press(t, m, key("tab"), key("n"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Settings › Pipeline "), "n goes to the problem")
	assert.Contains(t, rowOf(t, m.View(), "remote.webhook"), "▌")
}

func TestNStaysPutWhenAProblemHasNoKeyInSettings(t *testing.T) {
	c := newConfig()
	c.data = strings.Replace(c.data, "version  = 1\n", "version  = 1\nbogus = 2\n", 1)
	m := press(t, section(t, c, 6), key("down"), key("enter"), key("down"))
	require.NotEmpty(t, m.settings.problems)
	require.Contains(t, rowOf(t, m.View(), "mine"), "▌")
	m = press(t, m, key("n"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Settings › Code hosts › github "), line(m.View(), 0))
	assert.Contains(t, rowOf(t, m.View(), "mine"), "▌", "the same row stays selected")
}

func TestSavingAFileChangedOnDiskAsksBeforeOverwriting(t *testing.T) {
	c := newConfig()
	c.saveErr = []error{config.ErrChanged, config.ErrChanged}
	m := press(t, setTime(t, c, "17:30"), key("ctrl+s"))
	assert.Contains(t, m.View(), "The file changed on disk since Settings opened it.")
	m = press(t, m, key("n"))
	assert.Contains(t, m.View(), "Not saved: the file on disk is unchanged.")
	assert.Empty(t, c.saved)

	press(t, m, key("ctrl+s"), key("y"))
	require.Len(t, c.saved, 1)
	assert.Equal(t, []bool{true}, c.forced)
}

func TestASaveThatFailsSaysWhy(t *testing.T) {
	c := newConfig()
	c.saveErr = []error{errors.New("disk full")}
	m := press(t, setTime(t, c, "17:30"), key("ctrl+s"))
	assert.Contains(t, status(m.View()), "Error: disk full")
	assert.True(t, m.settings.dirty())
}

func TestLeavingWithUnsavedChangesAsksToSaveDiscardOrStay(t *testing.T) {
	c := newConfig()
	m := setTime(t, c, "17:30")
	m = press(t, m, key("esc"))
	view := m.View()
	assert.Contains(t, view, "1 unsaved change")
	assert.Contains(t, view, "schedule.time  17:00 → 17:30")
	assert.Contains(t, view, "s save and leave  d discard  esc stay")

	m = press(t, m, key("esc"))
	assert.NotContains(t, m.View(), "save and leave", "esc stays")

	m = press(t, m, key("esc"))
	_, cmd := m.Update(key("d"))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd(), "d leaves without saving")
	assert.Empty(t, c.saved)
}

func TestCtrlCAsksFirstWithUnsavedChanges(t *testing.T) {
	_, cmd := settingsModel(t, newConfig()).Update(key("ctrl+c"))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd(), "nothing unsaved quits at once")

	c := newConfig()
	next, cmd := setTime(t, c, "17:30").Update(key("ctrl+c"))
	assert.Nil(t, cmd, "unsaved changes ask first")
	m := next.(Model)
	assert.Contains(t, m.View(), "s save and leave  d discard  esc stay")

	_, cmd = m.Update(key("ctrl+c"))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd(), "a second ctrl+c quits")
	assert.Empty(t, c.saved)
}

func TestSaveAndLeaveGoesBackToTodayOnceSaved(t *testing.T) {
	c := newConfig()
	f := twoEntries()
	d := f.deps()
	c.wire(&d)
	m := New(context.Background(), d, tuesday).WithRenderer(lipgloss.NewRenderer(io.Discard))
	m.now = func() time.Time { return tuesday }
	m = sized(t, do(t, m, m.Init()), 80)
	m = press(t, m, key("c"), key("tab"), key("tab"), key("down"), key("enter"), key("ctrl+u"))
	m = press(t, m, keys(runes("17:30"), []tea.KeyMsg{key("enter"), key("esc"), key("s")})...)
	require.Len(t, c.saved, 1)
	assert.Contains(t, m.View(), "y run it now", "the install offer comes first")

	m = press(t, m, key("n"))
	assert.True(t, strings.HasPrefix(line(m.View(), 0), "devtrack › Today"), line(m.View(), 0))
}

func TestARefusedSaveAndLeaveDoesNotLeaveOnALaterSave(t *testing.T) {
	c := newConfig()
	m := press(t, section(t, c, 5), key("space"), key("esc"), key("s"))
	assert.Contains(t, m.View(), "Not saved: 1 problem")
	require.NotNil(t, m.settings)

	m = press(t, m, key("space"), key("ctrl+s"))
	require.Len(t, c.saved, 1)
	require.NotNil(t, m.settings, "still in Settings")
	assert.Contains(t, status(m.View()), "✓ Saved 1 change")
}

func TestSavingAScheduleChangeOffersToRunInstall(t *testing.T) {
	c := newConfig()
	m := press(t, sizedTo(t, setTime(t, c, "17:30"), 120, 50), key("ctrl+s"))
	assert.Contains(t, m.View(), "schedule.time changed: it takes effect after devtrack install runs again.")
	assert.Contains(t, m.View(), "y run devtrack install  n later")

	m = press(t, m, key("y"))
	assert.Equal(t, 1, c.installs)
	assert.Contains(t, m.View(), "Scheduled devtrack daily.")
	assert.Contains(t, status(m.View()), "✓ Ran devtrack install")

	m = press(t, setTime(t, newConfig(), "17:45"), key("ctrl+s"), key("n"))
	assert.NotContains(t, m.View(), "run devtrack install")
	assert.NotContains(t, m.View(), "takes effect after devtrack install runs again")
}

func TestSavingAChangeThatNeedsNoInstallOffersNothing(t *testing.T) {
	c := newConfig()
	m := press(t, section(t, c, 3), key("enter"), key("ctrl+u"))
	m = press(t, m, keys(runes("~/log"), []tea.KeyMsg{key("enter"), key("ctrl+s")})...)
	require.Len(t, c.saved, 1)
	assert.NotContains(t, m.View(), "run devtrack install")
	assert.Contains(t, status(m.View()), "✓ Saved 1 change")
}

// telegramOutput is an output section with a Telegram output.
const telegramOutput = "\n[[outputs]]\ntype = \"telegram\"\ntoken = \"env:TG\"\nchat_id = 1\n"

func TestSavingTheTimeZoneOrWhatStartsTheBotOffersToRunInstall(t *testing.T) {
	m := press(t, sizedTo(t, settingsModel(t, newConfig()), 120, 50), key("enter"), key("ctrl+u"))
	m = press(t, m, keys(runes("UTC"), []tea.KeyMsg{key("enter"), key("ctrl+s")})...)
	assert.Contains(t, m.View(), "timezone changed: it takes effect after devtrack install runs again.")

	c := newConfig()
	c.data += "\n[pipeline]\nmode = \"remote\"\nremote.webhook = \"https://n8n.example.com/x\"\n" + telegramOutput
	m = press(t, sizedTo(t, section(t, c, 5), 120, 50), key("space"), key("ctrl+s"))
	require.Len(t, c.saved, 1)
	assert.Contains(t, m.View(), "pipeline.mode changed: it takes effect after devtrack install runs again.", "local mode starts the bot")

	c = newConfig()
	m = press(t, section(t, c, 8), key("a"))
	m = press(t, m, keys([]tea.KeyMsg{key("right"), key("right"), key("enter")},
		runes("env:TG"), []tea.KeyMsg{key("enter")}, runes("1"), []tea.KeyMsg{key("enter"), key("esc"), key("ctrl+s")})...)
	require.Len(t, c.saved, 1)
	require.Contains(t, c.saved[0], `type = "telegram"`)
	assert.Contains(t, m.View(), "outputs changed: it takes effect after devtrack install runs again.", "a Telegram output starts the bot")

	c = newConfig()
	c.data += telegramOutput
	m = press(t, section(t, c, 8), key("D"), key("ctrl+s"))
	require.Len(t, c.saved, 1)
	assert.NotContains(t, m.View(), "run devtrack install", "install does not stop the bot")
}
