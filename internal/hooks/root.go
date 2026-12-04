package hooks

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/flockyn/devtrack/internal/platform"
)

// Condition returns the includeIf condition matching every repository under
// root, case-insensitive when foldCase is set. A leading ~ means home.
func Condition(root, home string, foldCase bool) (string, error) {
	dir, err := platform.ExpandHome(root, home)
	if err != nil {
		return "", fmt.Errorf("root %w", err)
	}
	if strings.ContainsAny(dir, "\n\x00") {
		return "", fmt.Errorf("root %q: contains a line break", root)
	}
	keyword := "gitdir:"
	if foldCase {
		keyword = "gitdir/i:"
	}
	return keyword + escapeGlob(strings.TrimSuffix(filepath.ToSlash(dir), "/")) + "/", nil
}

// Conditions returns the conditions for roots, without duplicates, in order.
func Conditions(roots []string, home string, foldCase bool) ([]string, error) {
	var out []string
	for _, r := range roots {
		c, err := Condition(r, home, foldCase)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, nil
}

// escapeGlob escapes the characters Git's wildmatch treats as patterns.
func escapeGlob(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(s)
}
