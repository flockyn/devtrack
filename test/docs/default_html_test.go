package docs_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// layout is the page around each guide.
const layout = "docs/_layouts/default.html"

// stripList is the Liquid list of name:title pairs the guide strip links.
var stripList = regexp.MustCompile(`\{% assign guides = "([^"]*)" \| split: "," %\}`)

func TestGuideLayoutMatchesTheLandingPage(t *testing.T) {
	t.Parallel()
	fixtures.UsesSiteAssets(t, layout, "../")
	fixtures.CarriesBrand(t, layout, "../")
}

func TestGuideStripIsANavigationLandmark(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, layout, `<div class="wrap guide-strip" role="navigation" aria-label="Guides">`, "does not mark the guide strip as navigation")
}

func TestGuideStripLinksEveryGuide(t *testing.T) {
	t.Parallel()
	m := stripList.FindStringSubmatch(fixtures.Read(t, layout))
	require.NotNil(t, m, "%s has no guide strip list", layout)
	var linked []string
	for pair := range strings.SplitSeq(m[1], ",") {
		name, _, _ := strings.Cut(pair, ":")
		linked = append(linked, name)
	}
	for _, guide := range fixtures.Guides(t) {
		name := strings.TrimSuffix(filepath.Base(guide), ".md")
		assert.Contains(t, linked, name, "the guide strip in %s does not link the %s guide", layout, name)
	}
}
