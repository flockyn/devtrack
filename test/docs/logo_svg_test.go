package docs_test

import (
	"testing"

	"github.com/flockyn/devtrack/test/fixtures"
)

func TestLogoIsTheBranchD(t *testing.T) {
	t.Parallel()
	fixtures.Has(t, "docs/logo.svg", fixtures.Bowl, "is not the branch d")
	fixtures.Has(t, "docs/logo.svg", `fill="`+fixtures.Amber+`"`, "has no amber commit node")
}
