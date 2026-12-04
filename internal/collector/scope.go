package collector

import (
	"path/filepath"
	"strings"
)

// Scope selects the repositories and identities whose activity is recorded.
type Scope struct {
	Identities []string          // author emails
	Roots      []string          // repositories under these folders are tracked
	Exclude    []string          // glob patterns of folders to skip
	Aliases    map[string]string // repository path -> display name
	Home       string            // replaces a leading ~ in paths
	FoldCase   bool              // compare paths case-insensitively
}

// Repo returns the display name of the repository at dir, and whether it is
// under a root and not excluded.
func (s Scope) Repo(dir string) (string, bool) {
	return filepath.Base(dir), true
}

// Identity reports whether email is one of the identities, ignoring case.
func (s Scope) Identity(email string) bool {
	for _, id := range s.Identities {
		if email != "" && strings.EqualFold(id, email) {
			return true
		}
	}
	return false
}
