package docs_test

import (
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
