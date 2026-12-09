package docs_test

import (
	"math"
	"regexp"
	"strconv"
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
	m := regexp.MustCompile(`\.how\.pinned \.step\.off \{ opacity: ([0-9.]+); \}`).FindStringSubmatch(fixtures.Read(t, stylesheet))
	require.NotNil(t, m, "%s does not set the opacity of the inactive steps", stylesheet)
	opacity, err := strconv.ParseFloat(m[1], 64)
	require.NoError(t, err)
	assert.InDelta(t, 0.6, opacity, 0.001, "inactive steps should show at 60 percent opacity")
}
