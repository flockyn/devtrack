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
