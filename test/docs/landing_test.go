package docs_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// amber is the accent colour of the brand, the commit node of the logo.
const amber = "#F2B84B"

// bowl is the round part of the logo's d, in docs/logo.svg and inline in the pages.
const bowl = `<circle cx="27" cy="40" r="13"`

// wordmark is the name beside the logo in the nav.
const wordmark = `<span class="wordmark">devtrack</span>`

// has reports whether the file at path, relative to the repository, holds want,
// naming the file rather than printing it when it does not.
func has(t *testing.T, path, want, what string) bool {
	t.Helper()
	return assert.True(t, strings.Contains(read(t, path), want), "%s %s: it lacks %q", path, what, want)
}

func TestLogoIsTheBranchD(t *testing.T) {
	t.Parallel()
	has(t, "docs/logo.svg", bowl, "is not the branch d")
	has(t, "docs/logo.svg", `fill="`+amber+`"`, "has no amber commit node")
}

func TestLandingPageCarriesInstallCommandsAndLogo(t *testing.T) {
	t.Parallel()
	const page = "docs/index.html"
	has(t, page, "curl -fsSL https://flockyn.github.io/devtrack/install.sh | bash", "lacks the macOS and Linux install command")
	has(t, page, "iwr https://flockyn.github.io/devtrack/install.ps1 | iex", "lacks the Windows install command")
	carriesBrand(t, page, "")
}

// carriesBrand checks that the page at path has the favicon, under prefix,
// and shows the logo with its wordmark.
func carriesBrand(t *testing.T, path, prefix string) {
	t.Helper()
	has(t, path, `<link rel="icon" type="image/svg+xml" href="`+prefix+`logo.svg">`, "has no favicon")
	has(t, path, bowl, "does not show the logo")
	has(t, path, wordmark, "does not show the wordmark")
}

// tailwindCDN is the Tailwind play CDN the pages loaded before the redesign.
const tailwindCDN = "cdn.tailwindcss.com"

// usesSiteAssets checks that the page at path loads the site's own stylesheet
// and script, under prefix, and not the Tailwind CDN.
func usesSiteAssets(t *testing.T, path, prefix string) {
	t.Helper()
	has(t, path, `<link rel="stylesheet" href="`+prefix+`site.css">`, "does not load the stylesheet")
	has(t, path, `<script src="`+prefix+`site.js" defer></script>`, "does not load the script")
	assert.False(t, strings.Contains(read(t, path), tailwindCDN), "%s loads the Tailwind CDN", path)
}

func TestLandingPageUsesSiteAssets(t *testing.T) {
	t.Parallel()
	usesSiteAssets(t, "docs/index.html", "")
}

func TestSiteAssetsExist(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"docs/site.css", "docs/site.js"} {
		assert.NotEmpty(t, strings.TrimSpace(read(t, path)), "%s is empty", path)
	}
}

func TestGuideLayoutMatchesTheLandingPage(t *testing.T) {
	t.Parallel()
	const layout = "docs/_layouts/default.html"
	usesSiteAssets(t, layout, "../")
	carriesBrand(t, layout, "../")
}
