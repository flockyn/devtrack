package hooks

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNamesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, n := range Names {
		assert.False(t, seen[n], "duplicate hook %s", n)
		seen[n] = true
	}
}

func TestRecordedHooksHaveShims(t *testing.T) {
	assert.Subset(t, Names, Recorded)
	assert.Subset(t, Recorded, stdinHooks)
}
