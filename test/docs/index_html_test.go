package docs_test

import (
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// page is the landing page.
const page = "docs/index.html"

func TestLandingPageCarriesInstallCommandsAndLogo(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, page, "curl -fsSL https://flockyn.github.io/devtrack/install.sh | bash", "lacks the macOS and Linux install command")
	fixtures.Has(t, page, "iwr https://flockyn.github.io/devtrack/install.ps1 | iex", "lacks the Windows install command")
	fixtures.CarriesBrand(t, page, "")
}

func TestLandingPageUsesSiteAssets(t *testing.T) {
	t.Parallel()
	fixtures.UsesSiteAssets(t, page, "")
}

func TestCopyButtonsAnnounceTheirResult(t *testing.T) {
	t.Parallel()
	const button = `<button type="button" class="copy"><span class="copy-label" aria-live="polite">Copy</span></button>`
	assert.Equal(t, 2, strings.Count(fixtures.Read(t, page), button),
		"%s should give each install command a copy button with a live label: %s", page, button)
}

// hero returns the landing page's hero section.
func hero(t *testing.T) string {
	t.Helper()
	html := fixtures.Read(t, page)
	start := strings.Index(html, `<section class="hero">`)
	end := strings.Index(html, `<figure class="demo-fig`)
	require.True(t, start >= 0 && end > start, "%s has no hero copy before the demo", page)
	return html[start:end]
}

func TestHeroShowsTheWholeInstallCommandAlone(t *testing.T) {
	t.Parallel()
	h := hero(t)
	assert.NotContains(t, h, "Read the guides", "the hero should show the install command without a guides link beside it")
	assert.Contains(t, h, "curl -fsSL https://flockyn.github.io/devtrack/install.sh | bash", "the hero should show the install command in full")
}

// script is the landing page's script, which drives the demo.
const script = "docs/site.js"

func TestDemoShowsTheSelectedEntryBox(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, page, `<div class="tui-box" id="t-box">`, "has no selected-entry box in the demo")
	fixtures.Has(t, script, "Commits come from Git and are read-only.", "does not say that a selected commit is read-only")
}

func TestDemoShowsTheQuickAddParsePanel(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, page, `<div class="tui-parse" id="t-parse">`, "has no quick add parse panel in the demo")
	fixtures.Has(t, script, "Type an entry: its parse shows here.", "does not prompt for an entry in the parse panel")
}

func TestDemoDimsTheEntryBeingTyped(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, page, `<div class="row sel" id="t-new">`, "has no row for the entry quick add types")
	fixtures.Has(t, "docs/site.css", ".row.ghost > span { color: var(--dim); }", "does not dim the entry being typed")
}

func TestDemoScalesToItsColumnInsteadOfScrolling(t *testing.T) {
	t.Parallel()
	wrapped := regexp.MustCompile(`id="demo-fit"[^>]*>\s*<div class="demo" id="demo">`)
	assert.True(t, wrapped.MatchString(fixtures.Read(t, page)), "%s does not wrap the demo in a box that scales it to fit", page)
	fixtures.Has(t, "docs/site.css", ".demo-fit { transform-origin: 0 0; }", "does not scale the demo from its top left corner")
	fixtures.Has(t, "docs/site.css", ".demo-scroll.fit { display: flow-root; overflow: clip; overflow-clip-margin: 4px; }", "still scrolls the demo once it fits, or clips its edge while it tilts")
	fixtures.Has(t, script, "window.addEventListener('resize', fitDemo);", "does not fit the demo again on resize")
	smallest := regexp.MustCompile(`var smallest = [0-9.]+;`)
	assert.True(t, smallest.MatchString(fixtures.Read(t, script)), "%s does not set the smallest scale of the demo", script)
}

// The hero's column is the window less the side padding of .wrap, which
// narrows below the phone breakpoint.
func TestDemoFitsWithoutScrollingFromLaptopsDownTo640(t *testing.T) {
	t.Parallel()
	demo := fixtures.Number(t, "docs/site.css", `\.demo \{ width: (\d+)px;`)
	pad := fixtures.Number(t, "docs/site.css", `\.wrap \{ max-width: \d+px; margin: 0 auto; padding: 0 (\d+)px; \}`)
	phonePad := fixtures.Number(t, "docs/site.css", `@media \(max-width: 759px\) \{\s*\.wrap \{ padding: 0 (\d+)px; \}`)
	smallest := fixtures.Number(t, script, `var smallest = ([0-9.]+);`)
	assert.InDelta(t, 0.575, smallest, 0.03, "the demo should shrink to about 0.575 before it scrolls")
	scale := func(width float64) float64 {
		p := pad
		if width < 760 {
			p = phonePad
		}
		return math.Min(1, (width-2*p)/demo)
	}
	for _, width := range []float64{1440, 1280, 1100, 1024, 900, 760, 640} {
		assert.GreaterOrEqual(t, scale(width), smallest, "at %vpx the demo would scroll instead of fitting (scale %.3f)", width, scale(width))
	}
	assert.Less(t, scale(390), smallest, "at 390px the demo should scroll rather than shrink to %.3f", scale(390))
}

// The TUI fills the terminal: the status line and key hints stay on its last
// lines while the body between them and the header takes what is left.
func TestDemoKeepsTheFooterOnTheTerminalsLastLines(t *testing.T) {
	t.Parallel()
	last := regexp.MustCompile(`(?s)<div class="tui-foot">\s*<div class="tui-status">.*?</div>\s*<div class="tui-hints" id="t-hints">.*?</div>\s*</div>(\s*</div>){5}\s*<figcaption>`)
	assert.True(t, last.MatchString(fixtures.Read(t, page)), "%s does not end the demo's terminal with a footer holding the status line and key hints", page)
	fixtures.Has(t, "docs/site.css", ".tui-body { flex: 1; min-height: 0; display: flex; flex-direction: column;", "does not lay the demo's terminal out as a full-height column")
	fixtures.Has(t, "docs/site.css", ".tui-main { flex: 1; min-height: 0;", "does not let the demo's body take the room between header and footer")
	fixtures.Has(t, "docs/site.css", ".tui-foot { flex: none;", "lets the demo's footer shrink or grow")
}

// As in the TUI, the selected-entry box and quick add sit right above the
// footer, the list taking the room above them.
func TestDemoDocksTheBoxAndQuickAddAboveTheFooter(t *testing.T) {
	t.Parallel()
	docked := regexp.MustCompile(`(?s)<div class="tui-left">\s*<div class="tui-rows" id="t-rows">.*?<div class="tui-box" id="t-box">.*?<div class="tui-add" id="t-add" hidden>`)
	assert.True(t, docked.MatchString(fixtures.Read(t, page)), "%s does not put the selected-entry box and quick add under the demo's list", page)
	fixtures.Has(t, "docs/site.css", ".tui-left { flex: 1; min-width: 0; display: flex; flex-direction: column; }", "does not stack the demo's list over the box and quick add")
	fixtures.Has(t, "docs/site.css", ".tui-rows { flex: 1; min-height: 0; overflow: hidden;", "does not let the demo's list take the room above the box and quick add")
}

// balanced returns the text of src from the first open after the first match
// of start, a regular expression, through its matching close.
func balanced(t *testing.T, src, start string, open, close byte) string {
	t.Helper()
	loc := regexp.MustCompile(start).FindStringIndex(src)
	require.NotNil(t, loc, "no %s", start)
	at := loc[0] + strings.IndexByte(src[loc[0]:], open)
	depth := 0
	for i := at; i < len(src); i++ {
		switch src[i] {
		case open:
			depth++
		case close:
			if depth--; depth == 0 {
				return src[at : i+1]
			}
		}
	}
	require.Fail(t, "unbalanced", "%s never closes", start)
	return ""
}

// hintText renders a JavaScript array of hint groups, each a list of [key,
// action] pairs, the way the TUI prints them on one line.
func hintText(t *testing.T, src string) string {
	t.Helper()
	var groups, keys, pair []string
	depth := 0
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '[':
			depth++
		case ']':
			switch depth {
			case 3:
				require.Len(t, pair, 2, "a hint is not a key and an action: %v", pair)
				keys, pair = append(keys, pair[0]+" "+pair[1]), nil
			case 2:
				groups, keys = append(groups, strings.Join(keys, "  ")), nil
			}
			depth--
		case '\'', '"':
			end := strings.IndexByte(src[i+1:], c)
			require.GreaterOrEqual(t, end, 0, "unclosed string in %s", src)
			pair = append(pair, src[i+1:i+1+end])
			i += end + 1
		}
	}
	return strings.Join(groups, " │ ")
}

// tuiHints returns the key hints under the status line of the TUI's golden
// screen name, wrapped lines joined as groups.
func tuiHints(t *testing.T, name string) string {
	t.Helper()
	golden := strings.TrimRight(fixtures.Read(t, "test/fixtures/tui/"+name+".golden.txt"), "\n")
	lines := strings.Split(golden, "\n")
	blank := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			blank = i
		}
	}
	require.Less(t, blank+2, len(lines), "%s has no hints under its status line", name)
	hints := lines[blank+2:]
	for i := range hints {
		hints[i] = strings.TrimRight(hints[i], " ")
	}
	return strings.Join(hints, " │ ")
}

func TestDemoHintsMatchTheTUI(t *testing.T) {
	t.Parallel()
	groups := balanced(t, fixtures.Read(t, script), `\bgroups\s*=\s*\{`, '{', '}')
	for _, c := range []struct{ golden, demo string }{
		{"today", "today"},
		{"quick_add", "add"},
		{"preview", "preview"},
	} {
		want := tuiHints(t, c.golden)
		got := hintText(t, balanced(t, groups, `\b`+c.demo+`\s*:\s*\[`, '[', ']'))
		assert.Equal(t, want, got, "%s's %s hints differ from the TUI's %s screen", script, c.demo, c.golden)
	}
}
