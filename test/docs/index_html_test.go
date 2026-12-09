package docs_test

import (
	"html"
	"math"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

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
	html := fixtures.Read(t, page)
	start, end := strings.Index(html, `<div class="tui-body"`), strings.Index(html, "<figcaption>")
	require.True(t, start >= 0 && end > start, "%s has no terminal body in the demo", page)
	body := fixtures.Div(t, html[start:end], `<div class="tui-body"`)
	foot := fixtures.Div(t, body, `<div class="tui-foot">`)
	inner := strings.TrimSpace(strings.TrimSuffix(body, "</div>"))
	assert.True(t, strings.HasSuffix(inner, foot), "%s does not end the demo's terminal with its footer", page)
	holds := regexp.MustCompile(`(?s)^<div class="tui-foot">\s*<div class="tui-status">.*?</div>\s*<div class="tui-hints" id="t-hints">.*?</div>\s*</div>$`)
	assert.True(t, holds.MatchString(foot), "%s's demo footer does not hold the status line and key hints", page)
}

// As in the TUI, the selected-entry box and quick add sit right above the
// footer, the list taking the room above them.
func TestDemoDocksTheBoxAndQuickAddAboveTheFooter(t *testing.T) {
	t.Parallel()
	docked := regexp.MustCompile(`(?s)<div class="tui-left">\s*<div class="tui-rows" id="t-rows">.*?<div class="tui-box" id="t-box">.*?<div class="tui-add" id="t-add" hidden>`)
	assert.True(t, docked.MatchString(fixtures.Read(t, page)), "%s does not put the selected-entry box and quick add under the demo's list", page)
}

func TestDemoHintsMatchTheTUI(t *testing.T) {
	t.Parallel()
	groups := fixtures.Balanced(t, fixtures.Read(t, script), `\bgroups\s*=\s*\{`, '{', '}')
	for _, c := range []struct{ golden, demo string }{
		{"today", "today"},
		{"quick_add", "add"},
		{"preview", "preview"},
	} {
		want := fixtures.TUIHints(t, c.golden)
		got := fixtures.HintText(t, fixtures.Balanced(t, groups, `\b`+c.demo+`\s*:\s*\[`, '[', ']'))
		assert.Equal(t, want, got, "%s's %s hints differ from the TUI's %s screen", script, c.demo, c.golden)
	}
}

// element returns the text of html from the first start through the first end
// after it, failing the test when either is missing.
func element(t *testing.T, html, start, end string) string {
	t.Helper()
	at := strings.Index(html, start)
	require.GreaterOrEqual(t, at, 0, "no %s", start)
	n := strings.Index(html[at:], end)
	require.GreaterOrEqual(t, n, 0, "%s never ends with %s", start, end)
	return html[at : at+n+len(end)]
}

func TestNavCarriesTheLogoTheSectionsAndAGitHubIcon(t *testing.T) {
	t.Parallel()
	nav := element(t, fixtures.Read(t, page), `<nav class="nav" id="nav">`, "</nav>")
	assert.Contains(t, nav, fixtures.Bowl, "the nav does not show the logo")
	for _, link := range []string{
		`<a href="#see" class="navlink" data-section="see">One day</a>`,
		`<a href="#readme" class="navlink" data-section="readme">How it works</a>`,
		`<a href="#privacy" class="navlink" data-section="privacy">Privacy</a>`,
		`<a href="#install" class="navlink" data-section="install">Install</a>`,
	} {
		assert.Contains(t, nav, link, "the nav does not link a section")
	}
	github := regexp.MustCompile(`<a href="https://github.com/flockyn/devtrack" class="icon-btn" aria-label="DevTrack on GitHub"[^>]*>\s*<svg[^>]*aria-hidden="true"`)
	assert.True(t, github.MatchString(nav), "the nav has no labelled GitHub icon link")
	fixtures.Has(t, stylesheet, ".nav { position: sticky; top: 0;", "does not keep the nav at the top")
}

// screenRE is a TUI picture: its name and the terminal's text, in markup.
var screenRE = regexp.MustCompile(`(?s)<div class="term" data-screen="([a-z_]+)"[^>]*>.*?<pre class="scr">(.*?)</pre>`)

// screens returns the page's TUI pictures by name, each the markup of its lines.
func screens(t *testing.T) map[string][]string {
	t.Helper()
	got := map[string][]string{}
	for _, m := range screenRE.FindAllStringSubmatch(fixtures.Read(t, page), -1) {
		got[m[1]] = strings.Split(m[2], "\n")
	}
	return got
}

// plain is a line of markup as the terminal shows it.
func plain(line string) string {
	return html.UnescapeString(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(line, ""))
}

// screenHints returns the key hints under a screen's status line, wrapped
// lines joined as groups, the way fixtures.TUIHints reads a golden screen.
func screenHints(lines []string) string {
	blank := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			blank = i
		}
	}
	var hints []string
	for _, l := range lines[min(blank+2, len(lines)):] {
		hints = append(hints, strings.TrimRight(l, " "))
	}
	return strings.Join(hints, " │ ")
}

// The pictures are the TUI as it runs 100 columns by 30 lines, on Wed 09:
// the strip has no day after today, and the logo stands for the name.
func TestTUIPicturesAreTheRealTUI(t *testing.T) {
	t.Parallel()
	all := screens(t)
	for name, golden := range map[string]string{
		"today": "today", "today_commit": "today", "quick_add": "quick_add", "preview": "preview",
		"settings": "settings", "settings_host": "settings_host", "settings_saved": "settings_saved", "settings_error": "settings_error",
	} {
		lines, ok := all[name]
		if !assert.True(t, ok, "%s has no %s picture", page, name) {
			continue
		}
		assert.Len(t, lines, 30, "the %s picture is not a full 30-line terminal", name)
		assert.True(t, strings.HasPrefix(lines[0], `<svg class="logo" viewBox="0 0 64 64"`), "the %s picture does not open with the logo for the name", name)
		head := plain(lines[0])
		assert.True(t, strings.HasPrefix(head, " › "), "the %s picture names more than the logo before its crumb: %q", name, head)
		for i, l := range lines {
			cols := utf8.RuneCountInString(plain(l))
			if i == 0 {
				cols += 2 // the logo
			}
			assert.LessOrEqual(t, cols, 100, "line %d of the %s picture is wider than the terminal", i, name)
		}
		assert.NotEmpty(t, strings.TrimSpace(plain(lines[len(lines)-1])), "the %s picture does not end with its footer", name)
		var text []string
		for _, l := range lines {
			text = append(text, plain(l))
		}
		assert.Equal(t, fixtures.TUIHints(t, golden), screenHints(text), "the %s picture's hints differ from the TUI's %s screen", name, golden)
		if !strings.HasPrefix(name, "settings") {
			assert.True(t, strings.HasSuffix(head, "‹ Tue 08  [Wed 09 3]"), "the %s picture's strip is not the day before and today: %q", name, head)
			assert.True(t, strings.HasPrefix(head, " › Today"), "the %s picture's crumb does not name today: %q", name, head)
		}
	}
}
