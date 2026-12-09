package docs_test

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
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
	const button = `<button type="button" class="copy" aria-label="Copy the install command">`
	const label = `<span class="copy-label" aria-live="polite"></span></button>`
	html := fixtures.Read(t, page)
	assert.Equal(t, 2, strings.Count(html, button),
		"%s should give each install command a labelled copy button: %s", page, button)
	assert.Equal(t, 2, strings.Count(html, label),
		"%s should give each copy button a live label: %s", page, label)
	fixtures.Has(t, script, "say('Copied');", "does not say that the command was copied")
}

// usage returns the install command that the script at path documents in its header.
func usage(t *testing.T, path string) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^#\s+((?:curl|iwr) \S.*)$`).FindStringSubmatch(fixtures.Read(t, path))
	require.NotNil(t, m, "%s documents no install command", path)
	return m[1]
}

// The hero's install box has a tab per system, each showing the command its
// script documents, with a copy button.
func TestInstallBoxShowsEachScriptsCommandInATab(t *testing.T) {
	t.Parallel()
	h := hero(t)
	box := element(t, h, `<div class="get" id="get">`, "\n                    </div>\n")
	assert.Contains(t, box, `<div class="os-tabs" role="tablist" aria-label="Operating system">`, "the install box has no labelled tab list")
	for _, c := range []struct{ id, label, prompt, script string }{
		{"unix", "macOS / Linux", "$", "docs/install.sh"},
		{"win", "Windows", "PS&gt;", "docs/install.ps1"},
	} {
		tab := regexp.MustCompile(`<button type="button" class="os-tab" role="tab" id="tab-` + c.id + `" aria-controls="panel-` + c.id + `" aria-selected="(true|false)"[^>]*>` + regexp.QuoteMeta(c.label) + `</button>`)
		assert.True(t, tab.MatchString(box), "the install box has no %s tab", c.label)
		panel := element(t, box, `<div class="cmd-box" role="tabpanel" id="panel-`+c.id+`" aria-labelledby="tab-`+c.id+`">`, "</button>")
		assert.Contains(t, panel, `<code class="cmd"><span class="accent">`+c.prompt+`</span> <span class="cmd-text">`+usage(t, c.script)+`</span></code>`,
			"the %s tab does not show the command %s documents", c.label, c.script)
		assert.Contains(t, panel, `<button type="button" class="copy" aria-label="Copy the install command">`, "the %s tab has no copy button", c.label)
	}
}

// hero returns the landing page's hero section.
func hero(t *testing.T) string {
	t.Helper()
	return element(t, fixtures.Read(t, page), `<section class="hero">`, "</section>")
}

func TestHeroShowsTheWholeInstallCommandAlone(t *testing.T) {
	t.Parallel()
	h := hero(t)
	assert.NotContains(t, h, "Read the guides", "the hero should show the install command without a guides link beside it")
	assert.Contains(t, h, "curl -fsSL https://flockyn.github.io/devtrack/install.sh | bash", "the hero should show the install command in full")
}

// script is the landing page's script.
const script = "docs/site.js"

func TestHeroLeadsWithTheHeadlineAndSubLine(t *testing.T) {
	t.Parallel()
	h := hero(t)
	assert.Contains(t, h, `<h1>Stop writing your daily report<br> <span class="quiet">from memory.</span></h1>`, "the hero has no headline")
	assert.Contains(t, h, "DevTrack records your Git work as you go and writes the day up for you.", "the hero has no sub-line")
}

// tileRE is a hero tile: the picture it zooms and its label.
var tileRE = regexp.MustCompile(`<button type="button" class="tile" data-zoom="([a-z_]+)" aria-label="Zoom: ([^"]+)"></button>`)

func TestHeroTilesZoomTheTUIPictures(t *testing.T) {
	t.Parallel()
	h := hero(t)
	assert.Equal(t, 3, strings.Count(h, `<div class="col`), "the hero should show three columns of tiles")
	tiles := tileRE.FindAllStringSubmatch(h, -1)
	assert.GreaterOrEqual(t, len(tiles), 8, "the hero should show the TUI's screens as tiles")
	all := screens(t)
	shown := map[string]bool{}
	for _, tile := range tiles {
		assert.Contains(t, all, tile[1], "the tile %q zooms a picture the page does not have", tile[2])
		shown[tile[1]] = true
	}
	for _, name := range []string{"today", "quick_add", "preview", "settings"} {
		assert.True(t, shown[name], "no hero tile shows the %s picture", name)
	}
	fixtures.Has(t, page, `<dialog class="zoom" id="zoom" aria-labelledby="zoom-label">`, "has no dialog to zoom a tile into")
	fixtures.Has(t, page, `<button type="button" class="zoom-close" id="zoom-close">Close</button>`, "has no button to close the zoom")
	fixtures.Has(t, script, "if (e.target === zoom) zoom.close();", "does not close the zoom on a click outside the picture")
}

// The columns hold different screens: Quick add once, and the Today view
// in the first and the third.
func TestHeroColumnsMixTheScreens(t *testing.T) {
	t.Parallel()
	h := hero(t)
	assert.Equal(t, 1, strings.Count(h, `data-zoom="quick_add"`), "the hero shows the Quick add tile more than once")
	cols := strings.Split(h, `<div class="col`)[1:]
	require.Len(t, cols, 3, "the hero should show three columns of tiles")
	for i, col := range cols {
		cols[i], _, _ = strings.Cut(col, "</div>")
	}
	assert.Contains(t, cols[0], `data-zoom="today"`, "the first column has no Today view")
	assert.Contains(t, cols[2], `data-zoom="today"`, "the third column has no Today view")
}

// The script measures the pictures instead of repeating their size from the
// stylesheet.
func TestScriptReadsThePictureSize(t *testing.T) {
	t.Parallel()
	m := regexp.MustCompile(`\.term \{ width: (\d+)px; height: (\d+)px;`).FindStringSubmatch(fixtures.Read(t, stylesheet))
	require.NotNil(t, m, "%s does not size the TUI pictures", stylesheet)
	for _, size := range m[1:] {
		repeats := regexp.MustCompile(`\b` + size + `\b`).MatchString(fixtures.Read(t, script))
		assert.False(t, repeats, "%s repeats the pictures' size %spx", script, size)
	}
}

// The keyboard reaches the headline and the install box before the tiles.
func TestHeroCopyComesBeforeTheTiles(t *testing.T) {
	t.Parallel()
	h := hero(t)
	assert.Less(t, strings.Index(h, `<div class="wrap hero-in">`), strings.Index(h, `<div class="mosaic" id="mosaic">`), "the tiles come before the hero copy")
}

// Without the script the tiles can't zoom, so they are not shown.
func TestHeroTilesNeedTheScript(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, stylesheet, "html:not(.js) .mosaic { display: none; }", "shows tiles that can't zoom without the script")
}

func TestHeroTilesStopMovingForReducedMotion(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, stylesheet, ".mosaic .col { display: flex; flex-direction: column; gap: 18px; animation: up 90s linear infinite;", "does not scroll the tile columns")
	reduce := element(t, fixtures.Read(t, stylesheet), "@media (prefers-reduced-motion: reduce) {", "\n}\n")
	assert.Contains(t, reduce, ".mosaic .col { animation: none !important; }", "the tile columns keep moving when motion is reduced")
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
			count, _, _ := strings.Cut(plain(lines[2]), " ")
			strip := "‹ Tue 08 2  [Wed 09 " + count + "]"
			assert.True(t, strings.HasSuffix(head, strip), "the %s picture's strip is not the day before with its count and today: want %q in %q", name, strip, head)
			assert.True(t, strings.HasSuffix(lines[0], `Tue 08 <span class="d">2</span>  <span class="w a">[Wed 09 `+count+`]</span>`), "the %s picture does not dim the day before's count", name)
			assert.True(t, strings.HasPrefix(head, " › Today"), "the %s picture's crumb does not name today: %q", name, head)
		}
	}
}

// oneDay returns the pinned "One day" section.
func oneDay(t *testing.T) string {
	t.Helper()
	return element(t, fixtures.Read(t, page), `<section id="see" class="how">`, "\n        </section>")
}

func TestOneDayStepsFromACommitToTheTelegramMessage(t *testing.T) {
	t.Parallel()
	day := oneDay(t)
	assert.Contains(t, day, `<h2 class="big">One day,<br> <span class="quiet">start to finish.</span></h2>`, "the section has no heading")
	steps := regexp.MustCompile(`<button type="button" class="step" data-step="(\d)"><span class="t">([0-9:]+)</span><span class="h">([^<]+)</span>`).FindAllStringSubmatch(day, -1)
	var got []string
	for i, s := range steps {
		assert.Equal(t, strconv.Itoa(i), s[1], "the steps are out of order")
		got = append(got, s[2]+" "+s[3])
	}
	assert.Equal(t, []string{
		"09:30 You commit as usual",
		"10:00 Add what Git can’t see",
		"17:00 The daily run writes it up",
		"17:01 It lands where you read",
	}, got, "the section does not walk through the day in four steps")
}

func TestOneDayPictureFollowsTheStep(t *testing.T) {
	t.Parallel()
	day := oneDay(t)
	for k, want := range []string{
		`<div class="term" data-screen="today_commit"`,
		`<div class="term" data-screen="quick_add"`,
		"logs/2026/2026_W50_Dec_07-Dec_11.md",
		"Telegram",
	} {
		frame := element(t, day, `<figure class="frame" data-frame="`+strconv.Itoa(k)+`">`, "</figure>")
		assert.Contains(t, frame, want, "step %d's picture does not show what happens then", k)
		assert.Contains(t, frame, "<figcaption>", "step %d's picture has no caption", k)
	}
	fixtures.Has(t, script, "frames.forEach(function (f, k) { f.classList.toggle('on', k === at); });", "does not show the picture of the step in view")
	fixtures.Has(t, stylesheet, ".how.pinned .how-in { position: sticky; top: var(--nav);", "does not pin the section under the nav")
}

// A step's picture lists only the entries that exist by its time, and a
// picture shown in more than one place is the same everywhere.
func TestOneDayPicturesShowOnlyWhatHappenedByThen(t *testing.T) {
	t.Parallel()
	day := oneDay(t)
	all := map[string][]string{}
	for _, m := range screenRE.FindAllStringSubmatch(fixtures.Read(t, page), -1) {
		if seen, ok := all[m[1]]; ok {
			assert.Equal(t, seen, strings.Split(m[2], "\n"), "the copies of the %s picture differ", m[1])
		}
		all[m[1]] = strings.Split(m[2], "\n")
	}
	row := regexp.MustCompile(`^[▌ ] (\d\d:\d\d)`)
	for k, then := range []string{"09:30", "10:00"} {
		frame := element(t, day, `<figure class="frame" data-frame="`+strconv.Itoa(k)+`">`, "</figure>")
		m := screenRE.FindStringSubmatch(frame)
		if !assert.NotNil(t, m, "step %d has no TUI picture", k) {
			continue
		}
		lines := strings.Split(m[2], "\n")
		for _, l := range lines[4:] {
			if strings.TrimSpace(plain(l)) == "" {
				break
			}
			at := row.FindStringSubmatch(plain(l))
			if assert.NotNil(t, at, "the %s picture's list has a line that is not an entry: %q", m[1], plain(l)) {
				assert.LessOrEqual(t, at[1], then, "the %s picture, at %s, lists an entry from later: %q", m[1], then, plain(l))
			}
		}
	}
}

// readme returns the README-style section of short entries.
func readme(t *testing.T) string {
	t.Helper()
	return element(t, fixtures.Read(t, page), `<section id="readme" class="wrap readme">`, "\n        </section>")
}

// The entries, in order: their ids and headings.
var entries = []struct{ id, heading string }{
	{"r-today", "The Today view"},
	{"r-log", "Your log, your repo"},
	{"r-deliver", "Delivered where you read"},
	{"privacy", "Private by design"},
	{"install", "Set up"},
	{"r-faq", "Questions"},
}

func TestReadmeEntriesHaveANumberedTableOfContents(t *testing.T) {
	t.Parallel()
	r := readme(t)
	toc := element(t, r, `<nav class="toc" aria-label="On this page">`, "</nav>")
	last := -1
	for i, e := range entries {
		link := fmt.Sprintf(`<a href="#%s"><span class="n">%02d</span>%s</a>`, e.id, i+1, e.heading)
		assert.Contains(t, toc, link, "the table of contents does not link %s", e.heading)
		at := strings.Index(r, `<article id="`+e.id+`" class="entry">`)
		assert.Greater(t, at, last, "the %s entry is missing or out of order", e.heading)
		last = at
		assert.Contains(t, r, `<h2><span class="hash" aria-hidden="true">##</span>`+e.heading+`</h2>`, "the %s entry has no heading", e.heading)
	}
	fixtures.Has(t, stylesheet, ".toc { position: sticky; top: calc(var(--nav) + 40px);", "does not keep the table of contents in view")
}

func TestTodayEntryShowsTheTUIInTabs(t *testing.T) {
	t.Parallel()
	today := element(t, readme(t), `<article id="r-today" class="entry">`, "</article>")
	assert.Contains(t, today, `<div class="chips" role="tablist" aria-label="Screens of the TUI">`, "the Today entry has no labelled tab list")
	for i, c := range []struct{ id, label, screen string }{
		{"today", "Today", "today"},
		{"add", "Quick add", "quick_add"},
		{"preview", "Preview", "preview"},
		{"settings", "Settings", "settings"},
	} {
		tab := regexp.MustCompile(`<button type="button" class="chip" role="tab" id="tab-` + c.id + `" aria-controls="panel-` + c.id + `" aria-selected="(true|false)"[^>]*>` + c.label + ` <span class="n">` + strconv.Itoa(i+1) + `</span></button>`)
		assert.True(t, tab.MatchString(today), "the Today entry has no %s tab", c.label)
		panel := element(t, today, `<div class="shot" role="tabpanel" id="panel-`+c.id+`" aria-labelledby="tab-`+c.id+`">`, "</figure>")
		assert.Contains(t, panel, `<div class="term" data-screen="`+c.screen+`"`, "the %s tab does not show the TUI's %s screen", c.label, c.screen)
		assert.Contains(t, panel, "<figcaption>", "the %s tab has no caption", c.label)
	}
}

func TestDeliveredEntryListsWhatItWorksWith(t *testing.T) {
	t.Parallel()
	deliver := element(t, readme(t), `<article id="r-deliver" class="entry">`, "</article>")
	list := element(t, deliver, `<ul class="works" aria-label="Works with">`, "</ul>")
	for _, name := range []string{"GitLab", "GitHub", "Anthropic", "OpenAI-compatible", "Ollama", "Telegram", "Google Drive", "Webhook", "Folder"} {
		assert.Contains(t, list, `<li class="tag">`+name+`</li>`, "the Delivered entry does not say it works with %s", name)
	}
}

func TestQuestionsEntryAnswersInDisclosures(t *testing.T) {
	t.Parallel()
	faq := element(t, readme(t), `<article id="r-faq" class="entry">`, "</article>")
	assert.Equal(t, 4, strings.Count(faq, "<details><summary>"), "the Questions entry should answer four questions")
}

// fonts is the Google Fonts stylesheet the pages load: Geist and Geist Mono
// for the site, JetBrains Mono for the TUI pictures.
const fonts = `<link href="https://fonts.googleapis.com/css2?family=Geist:wght@300;400;500;600&amp;family=Geist+Mono:wght@400;500&amp;family=JetBrains+Mono:wght@400;700&amp;display=swap" rel="stylesheet">`

func TestPagesUseGeistAndGeistMono(t *testing.T) {
	t.Parallel()
	for _, path := range []string{page, layout} {
		fixtures.Has(t, path, fonts, "does not load Geist and Geist Mono")
		for _, old := range []string{"family=Inter", "Space+Grotesk"} {
			assert.NotContains(t, fixtures.Read(t, path), old, "%s still loads a font the redesign dropped", path)
		}
	}
	fixtures.Has(t, stylesheet, "--sans: Geist, system-ui, sans-serif;", "does not set Geist for text")
	fixtures.Has(t, stylesheet, "--mono: 'Geist Mono', ui-monospace, monospace;", "does not set Geist Mono for code")
	assert.NotContains(t, fixtures.Read(t, stylesheet), "Space Grotesk", "%s still sets the old heading font", stylesheet)
}

func TestLandingPageHasNoStatsRowOrRepeatedCallToAction(t *testing.T) {
	t.Parallel()
	html := fixtures.Read(t, page)
	assert.NotContains(t, html, `class="stats"`, "%s shows a stats row", page)
	for _, cmd := range []string{usage(t, "docs/install.sh"), usage(t, "docs/install.ps1")} {
		assert.Equal(t, 1, strings.Count(html, cmd), "%s should show %q once, in the hero", page, cmd)
	}
}

// Every control of the landing page is a button or link with a name: its
// text or an aria-label.
func TestLandingPageControlsAreLabelled(t *testing.T) {
	t.Parallel()
	for _, m := range regexp.MustCompile(`(?s)<(button|a)\b([^>]*)>(.*?)</(?:button|a)>`).FindAllStringSubmatch(fixtures.Read(t, page), -1) {
		text := strings.TrimSpace(regexp.MustCompile(`(?s)<svg.*?</svg>|<[^>]*>`).ReplaceAllString(m[3], ""))
		named := text != "" || strings.Contains(m[2], `aria-label="`)
		assert.True(t, named, "%s has a %s without a name: %s", page, m[1], m[0])
	}
}
