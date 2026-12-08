package diffs

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Reasons a file keeps only its path and counts.
const (
	SkipSecretFile = "secret file"
	SkipConfig     = "config"
	SkipLockFile   = "lock file"
	SkipVendored   = "vendored"
	SkipExcluded   = "excluded"
	SkipBinary     = "binary"
	SkipGenerated  = "generated"
	SkipDocs       = "docs"
)

// skipPatterns are the built-in path globs whose files keep no lines, with
// the reason.
var skipPatterns = []struct {
	reason   string
	patterns []string
}{
	{SkipSecretFile, []string{".env*", "*.env", "*.pem", "*.key", "*.p12", "*.pfx", "*.jks", "*secret*", "*credential*",
		"*secret*/**", "*credential*/**", "*.tfvars", "*.tfvars.json", "id_rsa*", "id_ed25519*", "id_ecdsa*", "id_dsa*",
		".npmrc", ".netrc", ".pypirc"}},
	{SkipConfig, []string{"config/**", "deploy/**", "k8s/**"}},
	{SkipLockFile, []string{"*.lock", "go.sum", "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "*.lockb"}},
	{SkipVendored, []string{"vendor/**", "node_modules/**"}},
}

// pathReason returns why the file at the slash path p, relative to the
// repository, keeps only its path and counts by its path alone, or "".
func pathReason(p string, exclude []string) string {
	for _, s := range skipPatterns {
		if matchAny(s.patterns, p) {
			return s.reason
		}
	}
	if matchAny(exclude, p) {
		return SkipExcluded
	}
	if matchAny(docPatterns, p) {
		return SkipDocs
	}
	return ""
}

// docPatterns are the path globs of documentation files.
var docPatterns = []string{"*.md", "*.rst", "*.adoc", "*.txt", "README*", "CHANGELOG*", "docs/**"}

// matchAny reports whether one of patterns matches p, ignoring case.
func matchAny(patterns []string, p string) bool {
	for _, pattern := range patterns {
		if matchPath(strings.ToLower(pattern), strings.ToLower(p)) {
			return true
		}
	}
	return false
}

// matchPath reports whether the glob pattern matches the slash path p: a
// pattern without "/" matches its file name, any other matches the path from
// any of its folders. A "**" segment matches any number of segments.
func matchPath(pattern, p string) bool {
	if !strings.Contains(pattern, "/") {
		ok, err := path.Match(pattern, path.Base(p))
		return err == nil && ok
	}
	ps, segs := strings.Split(pattern, "/"), strings.Split(p, "/")
	for i := range segs {
		if matchSegments(ps, segs[i:]) {
			return true
		}
	}
	return false
}

func matchSegments(ps, ds []string) bool {
	if len(ps) == 0 {
		return len(ds) == 0
	}
	if ps[0] == "**" {
		for i := range len(ds) + 1 {
			if matchSegments(ps[1:], ds[i:]) {
				return true
			}
		}
		return false
	}
	if len(ds) == 0 {
		return false
	}
	ok, err := path.Match(ps[0], ds[0])
	return err == nil && ok && matchSegments(ps[1:], ds[1:])
}

// generatedMarker matches a line that says its file is generated.
var generatedMarker = regexp.MustCompile(`(?i)generated|do not edit`)

// headLines is how many first lines of a file are read for the marker.
const headLines = 5

// generatedFile reports whether the file at the slash path p under dir has
// a generated marker in its first lines.
func generatedFile(dir, p string) bool {
	f, err := os.Open(filepath.Join(dir, filepath.FromSlash(p)))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for i := 0; i < headLines && sc.Scan(); i++ {
		if generatedMarker.MatchString(sc.Text()) {
			return true
		}
	}
	return false
}

// maxFileSize is the largest working-tree file read to follow its comments.
const maxFileSize = 4 << 20

// fileLines returns the lines of the file at the slash path p under dir, or
// nil when it can't be read or is too large.
func fileLines(dir, p string) []string {
	name := filepath.Join(dir, filepath.FromSlash(p))
	if fi, err := os.Lstat(name); err != nil || !fi.Mode().IsRegular() || fi.Size() > maxFileSize {
		return nil
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return nil
	}
	return strings.Split(string(b), "\n")
}

// generatedHunks reports whether hunks start at the file's first line with
// a generated marker in their first lines, as a deleted file's do.
func generatedHunks(hunks []string) bool {
	if len(hunks) == 0 || !strings.HasPrefix(hunks[0], "@@ -1,") && !strings.HasPrefix(hunks[0], "@@ -1 ") {
		return false
	}
	for _, line := range hunks[1:min(len(hunks), 1+headLines)] {
		if generatedMarker.MatchString(line) {
			return true
		}
	}
	return false
}
