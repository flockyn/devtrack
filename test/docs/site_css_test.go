package docs_test

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// stylesheet is the site's own stylesheet.
const stylesheet = "docs/site.css"

// colourVar returns the hex value of the custom property name in the stylesheet.
func colourVar(t *testing.T, name string) string {
	t.Helper()
	m := regexp.MustCompile(`--` + name + `:\s*#([0-9A-Fa-f]{6});`).FindStringSubmatch(fixtures.Read(t, stylesheet))
	require.NotNil(t, m, "%s has no colour --%s", stylesheet, name)
	return m[1]
}

// luminance returns the relative luminance of the hex colour, as WCAG defines it.
func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	var l float64
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		v, err := strconv.ParseUint(hex[2*i:2*i+2], 16, 8)
		require.NoError(t, err)
		c := float64(v) / 255
		if c <= 0.03928 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		l += weight * c
	}
	return l
}

func TestTextColoursReachContrastOnInk(t *testing.T) {
	t.Parallel()
	ink := luminance(t, colourVar(t, "ink"))
	for _, name := range []string{"text", "soft", "muted", "dim", "faint"} {
		fg := luminance(t, colourVar(t, name))
		ratio := (math.Max(fg, ink) + 0.05) / (math.Min(fg, ink) + 0.05)
		assert.GreaterOrEqual(t, ratio, 4.5, "--%s on --ink has a contrast of %.2f:1", name, ratio)
	}
}

func TestInactiveStepsStayReadableWhilePinned(t *testing.T) {
	t.Parallel()
	opacity := fixtures.Number(t, stylesheet, `\.how\.pinned \.step\.off \{ opacity: ([0-9.]+); \}`)
	assert.InDelta(t, 0.6, opacity, 0.001, "inactive steps should show at 60 percent opacity")
}

// standardScrollbars is the block that Firefox, without WebKit's scrollbar
// pseudo-elements, reads instead of them.
const standardScrollbars = "@supports not selector(::-webkit-scrollbar) {"

func TestScrollbarsAreThinAndRounded(t *testing.T) {
	t.Parallel()
	for _, rule := range []struct{ want, what string }{
		{"::-webkit-scrollbar { width: 6px; height: 6px; background: transparent; }", "does not make the WebKit scrollbars thin"},
		{"::-webkit-scrollbar-track, ::-webkit-scrollbar-corner { background: transparent; }", "does not clear the WebKit scrollbar track"},
		{"::-webkit-scrollbar-thumb { border-radius: 999px; background: var(--thumb); }", "does not round the WebKit scrollbar thumb"},
		{"::-webkit-scrollbar-thumb:hover { background: var(--thumb-hover); }", "does not strengthen the WebKit thumb on hover"},
		{"::-webkit-scrollbar-button { display: none; }", "does not hide the WebKit scrollbar arrows"},
		{standardScrollbars, "does not give browsers without WebKit's scrollbars the standard properties"},
		{"html, * { scrollbar-width: thin; scrollbar-color: var(--thumb) transparent; }", "does not make the standard scrollbars thin with a clear track"},
		{":not(html):hover { scrollbar-color: var(--thumb-hover) transparent; }", "does not strengthen the standard thumb on hover"},
	} {
		fixtures.Has(t, stylesheet, rule.want, rule.what)
	}
}

func TestScrollbarThumbUsesTheTextInk(t *testing.T) {
	t.Parallel()
	css := fixtures.Read(t, stylesheet)
	for _, name := range []string{"thumb", "thumb-hover"} {
		m := regexp.MustCompile(`--` + name + `: color-mix\(in srgb, var\(--text\) (\d+)%, transparent\);`).FindStringSubmatch(css)
		if !assert.NotNil(t, m, "%s does not mix --%s from the text ink", stylesheet, name) {
			continue
		}
		pct, err := strconv.Atoi(m[1])
		require.NoError(t, err)
		assert.LessOrEqual(t, pct, 45, "--%s should be a light ink at low opacity", name)
	}
}

// Chromium ignores the WebKit scrollbar rules of any element that sets the
// standard properties, so those stay inside the block for other browsers.
func TestStandardScrollbarPropertiesStayOutOfChromium(t *testing.T) {
	t.Parallel()
	css := fixtures.Read(t, stylesheet)
	start := strings.Index(css, standardScrollbars)
	require.GreaterOrEqual(t, start, 0, "%s has no block for the standard scrollbar properties", stylesheet)
	end := start + strings.Index(css[start:], "\n}\n")
	outside := css[:start] + css[end:]
	for _, m := range regexp.MustCompile(`[^{}]*\{[^{}]*scrollbar-(?:width|color):[^;]*;`).FindAllString(outside, -1) {
		assert.Contains(t, m, "scrollbar-width: none", "%s sets a standard scrollbar property outside the block: %s", stylesheet, strings.TrimSpace(m))
	}
}

func TestGuideStripKeepsItsScrollbarHidden(t *testing.T) {
	t.Parallel()
	hidden := regexp.MustCompile(`\.guide-strip \{[^}]*scrollbar-width: none;`)
	assert.True(t, hidden.MatchString(fixtures.Read(t, stylesheet)), "%s does not hide the guide strip's scrollbar: no rule matches %s", stylesheet, hidden)
	fixtures.Has(t, stylesheet, ".guide-strip::-webkit-scrollbar { display: none; }", "does not hide the guide strip's WebKit scrollbar")
}

// The demo's terminal is a full-height column: the body between header and
// footer takes what is left, and the footer keeps its size.
func TestDemoTerminalKeepsTheFooterOnItsLastLines(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, stylesheet, ".tui-body { flex: 1; min-height: 0; display: flex; flex-direction: column;", "does not lay the demo's terminal out as a full-height column")
	fixtures.Has(t, stylesheet, ".tui-main { flex: 1; min-height: 0;", "does not let the demo's body take the room between header and footer")
	fixtures.Has(t, stylesheet, ".tui-foot { flex: none;", "lets the demo's footer shrink or grow")
}

// The demo's list takes the room above the selected-entry box and quick add.
func TestDemoListStacksOverTheBoxAndQuickAdd(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, stylesheet, ".tui-left { flex: 1; min-width: 0; display: flex; flex-direction: column; }", "does not stack the demo's list over the box and quick add")
	fixtures.Has(t, stylesheet, ".tui-rows { flex: 1; min-height: 0; overflow: hidden;", "does not let the demo's list take the room above the box and quick add")
}
