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
