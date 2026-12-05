package update

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func releases(tags ...string) []Release {
	var rs []Release
	for _, tag := range tags {
		rs = append(rs, Release{Tag: tag, Prerelease: strings.Contains(tag, "-")})
	}
	return rs
}

func TestNewest(t *testing.T) {
	all := releases("v0.9.0", "v1.0.0", "v0.10.0-rc.1", "v0.10.0-rc.10", "v0.10.0-rc.2", "v0.3.1", "v1.1.0-rc.1")
	for name, tc := range map[string]struct {
		current string
		major   bool
		want    string
	}{
		"stays within the major":         {"0.3.1", false, "v0.9.0"},
		"--major crosses majors":         {"0.3.1", true, "v1.0.0"},
		"a prerelease takes prereleases": {"0.10.0-rc.2", false, "v0.10.0-rc.10"},
		"rc.10 is newer than rc.2":       {"v0.10.0-rc.1", false, "v0.10.0-rc.10"},
		"prerelease crossing majors":     {"0.10.0-rc.1", true, "v1.1.0-rc.1"},
		"stable skips prereleases":       {"1.0.0", true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok, err := Newest(all, tc.current, tc.major)
			require.NoError(t, err)
			assert.Equal(t, tc.want != "", ok)
			assert.Equal(t, tc.want, got.Tag)
		})
	}
}

func TestNewestSkipsDrafts(t *testing.T) {
	rs := releases("v0.2.0", "v0.3.0")
	rs[1].Draft = true
	got, ok, err := Newest(rs, "0.1.0", false)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "v0.2.0", got.Tag)
}

func TestNewestFinalIsNewerThanItsPrerelease(t *testing.T) {
	got, ok, err := Newest(releases("v0.10.0-rc.3", "v0.10.0"), "0.10.0-rc.3", false)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "v0.10.0", got.Tag)
}

func TestNewestRejectsUnknownVersion(t *testing.T) {
	_, _, err := Newest(releases("v0.2.0"), "dev", false)
	assert.EqualError(t, err, `cannot update from version "dev": not a release build; install a release first`)
}
