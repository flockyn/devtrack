package fixtures

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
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

// Number returns the number that the first group of re captures in the file at
// path, relative to the repository, failing the test when nothing matches.
func Number(t *testing.T, path, re string) float64 {
	t.Helper()
	m := regexp.MustCompile(re).FindStringSubmatch(Read(t, path))
	require.NotNil(t, m, "%s lacks %s", path, re)
	v, err := strconv.ParseFloat(m[1], 64)
	require.NoError(t, err, "%s: %q is not a number", path, m[1])
	return v
}

// CarriesBrand checks that the page at path has the favicon, under prefix,
// and shows the logo with its wordmark, every inline logo drawn with the
// shapes of docs/logo.svg.
func CarriesBrand(t *testing.T, path, prefix string) {
	t.Helper()
	Has(t, path, `<link rel="icon" type="image/svg+xml" href="`+prefix+`logo.svg">`, "has no favicon")
	Has(t, path, Bowl, "does not show the logo")
	Has(t, path, wordmark, "does not show the wordmark")
	want := logoShapes(Read(t, "docs/logo.svg"))
	for _, svg := range inlineLogo.FindAllString(Read(t, path), -1) {
		assert.Equal(t, want, logoShapes(svg), "%s draws a logo whose shapes differ from docs/logo.svg", path)
	}
}

var (
	inlineLogo = regexp.MustCompile(`(?s)<svg[^>]*viewBox="0 0 64 64".*?</svg>`)
	shape      = regexp.MustCompile(`<(circle|path)\b[^>]*>`)
	geometry   = regexp.MustCompile(`\b(cx|cy|r|d|stroke-width|stroke-linecap)="([^"]*)"`)
)

// logoShapes lists the circles and paths of an SVG logo by their geometry,
// leaving out their colours.
func logoShapes(svg string) []string {
	var shapes []string
	for _, m := range shape.FindAllStringSubmatch(svg, -1) {
		s := m[1]
		for _, a := range geometry.FindAllStringSubmatch(m[0], -1) {
			s += " " + a[1] + "=" + a[2]
		}
		shapes = append(shapes, s)
	}
	return shapes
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

// Div returns the div of html that opens with start through its matching
// close, failing the test when there is none.
func Div(t *testing.T, html, start string) string {
	t.Helper()
	at := strings.Index(html, start)
	require.GreaterOrEqual(t, at, 0, "no %s", start)
	depth := 0
	for i := at; i < len(html); i++ {
		switch {
		case strings.HasPrefix(html[i:], "<div"):
			depth++
		case strings.HasPrefix(html[i:], "</div>"):
			if depth--; depth == 0 {
				return html[at : i+len("</div>")]
			}
		}
	}
	require.Fail(t, "unbalanced", "%s never closes", start)
	return ""
}
