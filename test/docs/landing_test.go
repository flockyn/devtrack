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
