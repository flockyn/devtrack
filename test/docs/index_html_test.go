package docs_test

import (
	"testing"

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
