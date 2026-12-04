package collector

import (
	"path"
	"path/filepath"
	"slices"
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
	d := s.norm(dir)
	if !slices.ContainsFunc(s.Roots, func(r string) bool { return within(d, s.norm(r)) }) {
		return "", false
	}
	if slices.ContainsFunc(s.Exclude, func(p string) bool { return matchParents(s.normGlob(p), d) }) {
		return "", false
	}
	for p, name := range s.Aliases {
		if s.norm(p) == d {
			return name, true
		}
	}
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

// norm returns p with ~ expanded and symlinks resolved when it exists, in
// slash form, lower-cased when folding case.
func (s Scope) norm(p string) string {
	p = s.expand(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return s.fold(filepath.ToSlash(filepath.Clean(p)))
}

// normGlob returns pattern like norm, resolving only its part before the
// first segment with a glob character.
func (s Scope) normGlob(pattern string) string {
	segs := strings.Split(filepath.ToSlash(s.expand(pattern)), "/")
	i := slices.IndexFunc(segs, func(seg string) bool { return strings.ContainsAny(seg, "*?[") })
	if i < 0 {
		return s.norm(pattern)
	}
	prefix := strings.Join(segs[:i], "/")
	if prefix != "" {
		prefix = s.norm(filepath.FromSlash(prefix))
	}
	return strings.TrimSuffix(prefix, "/") + "/" + s.fold(strings.Join(segs[i:], "/"))
}

// expand replaces a leading ~ with Home.
func (s Scope) expand(p string) string {
	if s.Home != "" && (p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`)) {
		return filepath.Join(s.Home, p[1:])
	}
	return p
}

func (s Scope) fold(p string) string {
	if s.FoldCase {
		return strings.ToLower(p)
	}
	return p
}

// within reports whether the slash path dir is root or below it.
func within(dir, root string) bool {
	return dir == root || strings.HasPrefix(dir, strings.TrimSuffix(root, "/")+"/")
}

// matchParents reports whether the slash glob pattern matches dir or one of
// its parents. A "**" segment matches any number of segments.
func matchParents(pattern, dir string) bool {
	ps, ds := strings.Split(pattern, "/"), strings.Split(dir, "/")
	for n := len(ds); n > 0; n-- {
		if matchSegments(ps, ds[:n]) {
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
