package fixtures

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Amber is the accent colour of the brand, the commit node of the logo.
const Amber = "#F2B84B"

// Bowl is the round part of the logo's d, in docs/logo.svg and inline in the pages.
const Bowl = `<circle cx="27" cy="40" r="13"`

// wordmark is the name beside the logo in the nav.
const wordmark = `<span class="wordmark">devtrack</span>`

// tailwindCDN is the Tailwind play CDN the pages loaded before the redesign.
const tailwindCDN = "cdn.tailwindcss.com"

// RepoRoot returns the repository's root folder, found from this file.
func RepoRoot(t *testing.T) string {
	t.Helper()
	_, self, _, ok := runtime.Caller(0)
	require.True(t, ok, "locate fixtures source directory")
	return filepath.Join(filepath.Dir(self), "..", "..")
}

// Read returns the file at path, relative to the repository.
func Read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(RepoRoot(t), filepath.FromSlash(path)))
	require.NoError(t, err)
	return string(b)
}

// Guides returns the Markdown guides under docs/guides, relative to the repository.
func Guides(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(RepoRoot(t), "docs", "guides", "*.md"))
	require.NoError(t, err)
	for i, f := range files {
		files[i] = "docs/guides/" + filepath.Base(f)
	}
	return files
}

// Has reports whether the file at path, relative to the repository, holds want,
// naming the file rather than printing it when it does not.
func Has(t *testing.T, path, want, what string) bool {
	t.Helper()
	return assert.True(t, strings.Contains(Read(t, path), want), "%s %s: it lacks %q", path, what, want)
}

// CarriesBrand checks that the page at path has the favicon, under prefix,
// and shows the logo with its wordmark.
func CarriesBrand(t *testing.T, path, prefix string) {
	t.Helper()
	Has(t, path, `<link rel="icon" type="image/svg+xml" href="`+prefix+`logo.svg">`, "has no favicon")
	Has(t, path, Bowl, "does not show the logo")
	Has(t, path, wordmark, "does not show the wordmark")
}

// UsesSiteAssets checks that the page at path loads the site's own stylesheet
// and script, under prefix, that both hold something, and that it does not
// load the Tailwind CDN.
func UsesSiteAssets(t *testing.T, path, prefix string) {
	t.Helper()
	Has(t, path, `<link rel="stylesheet" href="`+prefix+`site.css">`, "does not load the stylesheet")
	Has(t, path, `<script src="`+prefix+`site.js" defer></script>`, "does not load the script")
	assert.False(t, strings.Contains(Read(t, path), tailwindCDN), "%s loads the Tailwind CDN", path)
	for _, asset := range []string{"docs/site.css", "docs/site.js"} {
		assert.NotEmpty(t, strings.TrimSpace(Read(t, asset)), "%s is empty", asset)
	}
}
