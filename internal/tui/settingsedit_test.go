package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// section returns Settings over c opened on the section n tabs after General.
func section(t *testing.T, c *configFake, n int) Model {
	t.Helper()
	return press(t, settingsModel(t, c), tabs(n)...)
}

// keys joins key groups into one sequence.
func keys(groups ...[]tea.KeyMsg) []tea.KeyMsg {
	var out []tea.KeyMsg
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

func TestATextKeyIsCheckedAsItIsTyped(t *testing.T) {
	m := section(t, newConfig(), 2)
	m = press(t, m, keys([]tea.KeyMsg{key("down"), key("enter"), key("ctrl+u")}, runes("25:00"))...)
	view := m.View()
	assert.Contains(t, view, `✗ "25:00" is not a time; use HH:MM`)
	assert.Contains(t, view, "enter set  esc cancel")

	m = press(t, m, key("enter"))
	view = m.View()
	assert.Equal(t, "▌ time           25:00 ●", rowOf(t, view, "time"))
	assert.Contains(t, view, `✗ "25:00" is not a time`, "the problem shows next to the key")
	assert.Contains(t, status(view), "● 1 unsaved change")
	assert.Contains(t, status(view), "✗ 1 problem")
	assert.Contains(t, view, "Schedule ● ✗ 1")
}

func TestEscLeavesATypedValueUnset(t *testing.T) {
	m := section(t, newConfig(), 2)
	m = press(t, m, keys([]tea.KeyMsg{key("down"), key("enter")}, runes("9"), []tea.KeyMsg{key("esc")})...)
	assert.Equal(t, "▌ time           17:00", rowOf(t, m.View(), "time"))
	assert.NotContains(t, status(m.View()), "unsaved")
}

func TestANumberKeyTakesOnlyAWholeNumber(t *testing.T) {
	m := section(t, newConfig(), 9)
	m = press(t, m, key("up"))
	for range 6 {
		m = press(t, m, key("down"))
	}
	require.Contains(t, rowOf(t, m.View(), "local_retention"), "▌")
	m = press(t, m, keys([]tea.KeyMsg{key("enter")}, runes("x"), []tea.KeyMsg{key("enter")})...)
	assert.Contains(t, m.View(), "✗ want a whole number")
	assert.Contains(t, m.View(), "enter set", "the input stays open")

	m = press(t, m, keys([]tea.KeyMsg{key("backspace")}, runes("30"), []tea.KeyMsg{key("enter")})...)
	assert.Equal(t, "▌ local_retention   30 ●", rowOf(t, m.View(), "local_retention"))
}

func TestSpaceFlipsAnOnOffKeyAndMovesAChoice(t *testing.T) {
	m := section(t, newConfig(), 1)
	m = press(t, m, key("down"), key("down"), key("down"), key("space"))
	assert.Equal(t, "▌ redaction.enabled   [x] on ●", rowOf(t, m.View(), "redaction.enabled"))

	m = section(t, newConfig(), 5)
	m = press(t, m, key("space"))
	assert.Equal(t, "▌ mode                local [remote] ●", rowOf(t, m.View(), "mode"))
	m = press(t, m, key("enter"))
	assert.Equal(t, "▌ mode                [local] remote ●", rowOf(t, m.View(), "mode"), "enter moves it too")
}

func TestXResetsAKeyToItsDefault(t *testing.T) {
	c := newConfig()
	m := section(t, c, 2)
	m = press(t, m, key("down"), key("x"))
	assert.Equal(t, "▌ time           17:00  default ●", rowOf(t, m.View(), "time"))
	assert.NotContains(t, string(m.settings.doc.Bytes()), "time = ")
}

func TestAListIsEditedLineByLine(t *testing.T) {
	m := section(t, newConfig(), 1)
	m = press(t, m, key("enter"))
	assert.Contains(t, m.View(), "› ~/code")
	assert.Contains(t, m.View(), "K J move")

	m = press(t, m, keys([]tea.KeyMsg{key("a")}, runes("~/work"), []tea.KeyMsg{key("enter")})...)
	assert.Equal(t, []any{"~/code", "~/work"}, value(t, m, "collect.roots"))
	m = press(t, m, key("K"))
	assert.Equal(t, []any{"~/work", "~/code"}, value(t, m, "collect.roots"))
	m = press(t, m, key("down"), key("enter"), key("ctrl+u"))
	m = press(t, m, keys(runes("~/src"), []tea.KeyMsg{key("enter")})...)
	assert.Equal(t, []any{"~/work", "~/src"}, value(t, m, "collect.roots"))
	m = press(t, m, key("d"), key("esc"))
	assert.Equal(t, []any{"~/work"}, value(t, m, "collect.roots"))
	assert.Equal(t, "▌ roots               ~/work ●", rowOf(t, m.View(), "roots"))
}

func TestAMapIsEditedAsPathEqualsName(t *testing.T) {
	m := section(t, newConfig(), 1)
	m = press(t, m, key("down"), key("down"), key("enter"))
	m = press(t, m, keys([]tea.KeyMsg{key("a")}, runes("~/code/web = site"), []tea.KeyMsg{key("enter")})...)
	assert.Equal(t, map[string]any{"~/code/shop-api": "shop", "~/code/web": "site"}, value(t, m, "collect.aliases"))

	m = press(t, m, keys([]tea.KeyMsg{key("a")}, runes("no name"), []tea.KeyMsg{key("enter")})...)
	assert.Contains(t, m.View(), `✗ write "no name" as path = name`)
	m = press(t, m, key("esc"), key("esc"))
	assert.Equal(t, "▌ aliases             ~/code/shop-api = shop, ~/code/web… ●", rowOf(t, m.View(), "aliases"))
}

func TestAMapPathMayHoldAnEqualsSign(t *testing.T) {
	m := section(t, newConfig(), 1)
	m = press(t, m, key("down"), key("down"), key("enter"))
	m = press(t, m, keys([]tea.KeyMsg{key("a")}, runes("~/code/a=b = ab"), []tea.KeyMsg{key("enter")})...)
	m = press(t, m, keys([]tea.KeyMsg{key("a")}, runes(`"~/code/x = y" = xy`), []tea.KeyMsg{key("enter")})...)
	assert.Equal(t, map[string]any{"~/code/shop-api": "shop", "~/code/a=b": "ab", "~/code/x = y": "xy"},
		value(t, m, "collect.aliases"))
	assert.Contains(t, m.View(), `"~/code/x = y" = xy`, "a path with = shows quoted")
}

func TestEmptyLinesAreDropped(t *testing.T) {
	m := section(t, newConfig(), 1)
	m = press(t, m, key("enter"), key("a"), key("enter"))
	assert.Equal(t, []any{"~/code"}, value(t, m, "collect.roots"))
	m = press(t, m, key("esc"), key("down"), key("down"), key("enter"), key("a"), key("space"), key("enter"))
	assert.Equal(t, map[string]any{"~/code/shop-api": "shop"}, value(t, m, "collect.aliases"))
	assert.NotContains(t, m.View(), "✗")
}

func TestDaysArePickedFromTheWeek(t *testing.T) {
	m := section(t, newConfig(), 2)
	m = press(t, m, key("enter"))
	assert.Contains(t, m.View(), "space pick")
	m = press(t, m, key("right"), key("space"), key("left"), key("left"), key("space"), key("enter"))
	assert.Equal(t, []any{"mon", "wed", "thu", "fri", "sun"}, value(t, m, "schedule.days"))
	assert.True(t, strings.HasSuffix(rowOf(t, m.View(), "days"), "[mon] tue [wed] [thu] [fri] sat [sun] ●"))
}

// value returns the edited value at path.
func value(t *testing.T, m Model, path string) any {
	t.Helper()
	v, _ := m.settings.doc.Value(path)
	return v
}
