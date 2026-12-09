package docs_test

import (
	"testing"

	"github.com/flockyn/devtrack/test/fixtures"
)

// layout is the page around each guide.
const layout = "docs/_layouts/default.html"

func TestGuideLayoutMatchesTheLandingPage(t *testing.T) {
	t.Parallel()
	fixtures.UsesSiteAssets(t, layout, "../")
	fixtures.CarriesBrand(t, layout, "../")
}
