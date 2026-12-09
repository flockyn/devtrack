package tui

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	env      map[string]string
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
		if _, right, ok := strings.Cut(l, "│ "); ok && strings.HasPrefix(strings.TrimLeft(right, "▌ "), label+" ") {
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

func TestSecretsAreNeverShown(t *testing.T) {
	m := section(t, newConfig(), 6)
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
