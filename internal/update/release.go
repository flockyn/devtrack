package update

import (
	"fmt"
	"strings"

	"golang.org/x/mod/semver"
)

// Release is a GitHub release as the releases API lists it.
type Release struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// Newest returns the newest release current may update to, and false when
// current is already the newest.
func Newest(releases []Release, current string, crossMajor bool) (Release, bool, error) {
	cur := "v" + strings.TrimPrefix(current, "v")
	if !semver.IsValid(cur) {
		return Release{}, false, fmt.Errorf("cannot update from version %q: not a release build; install a release first", current)
	}
	pre := semver.Prerelease(cur) != ""
	best, found := Release{}, false
	for _, r := range releases {
		switch {
		case r.Draft, r.Prerelease && !pre, !semver.IsValid(r.Tag):
			continue
		case !crossMajor && semver.Major(r.Tag) != semver.Major(cur):
			continue
		case semver.Compare(r.Tag, cur) <= 0, found && semver.Compare(r.Tag, best.Tag) <= 0:
			continue
		}
		best, found = r, true
	}
	return best, found, nil
}
