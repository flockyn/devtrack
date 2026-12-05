package update

import "strings"

// Manager returns the command that updates exe when a package manager
// installed it, or "" when devtrack may replace it. Only deb and rpm
// packages put binaries in /usr/bin; the install scripts never do.
func Manager(exe string) string {
	p := strings.ToLower(strings.ReplaceAll(exe, `\`, "/"))
	switch {
	case strings.Contains(p, "/cellar/"), strings.Contains(p, "/caskroom/"):
		return "brew upgrade devtrack"
	case strings.Contains(p, "/scoop/apps/"):
		return "scoop update devtrack"
	case p == "/usr/bin/devtrack":
		return "sudo apt install --only-upgrade devtrack, or sudo dnf upgrade devtrack"
	}
	return ""
}
