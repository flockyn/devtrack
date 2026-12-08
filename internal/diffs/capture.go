package diffs

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/flockyn/devtrack/internal/gitx"
)

// Capturer records commits' changes in its mode.
type Capturer struct {
	Mode     string              // off, stats or lines
	MaxLines int                 // changed lines kept per commit; more falls back to stats
	Exclude  []string            // path globs whose lines are never kept, besides the defaults
	Strict   bool                // a file with a secret keeps no lines, rather than masking it
	Redact   func(string) string // masks the user's patterns in the body, paths and lines; nil masks none
}

// Capture returns the record of the commit sha in the repository at dir, or
// nil when its mode is off or the commit is a merge. Past MaxLines, or out of
// time after the line counts, it records stats.
func (c Capturer) Capture(ctx context.Context, dir, sha string) (*Record, error) {
	if c.Mode != ModeStats && c.Mode != ModeLines {
		return nil, nil
	}
	args := []string{"-C", dir, "-c", "core.quotepath=off", "show", "--no-color", "--no-ext-diff",
		"--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--format=%P%x00%b%x00", "--numstat"}
	if c.Mode == ModeLines {
		args = append(args, "--patch", "--unified=0")
	}
	p := &parser{max: c.MaxLines, dir: dir, exclude: c.Exclude, lines: c.Mode == ModeLines}
	err := gitx.Lines(ctx, p.line, append(args, sha, "--")...)
	switch {
	case p.merge:
		return nil, nil
	case err != nil && !p.counted:
		return nil, err
	}
	body, _ := maskSecrets(strings.TrimSpace(p.body))
	r := &Record{V: Version, SHA: Short(sha), Mode: c.Mode, Body: body, Files: p.files}
	switch {
	case p.over:
		r.Why = fmt.Sprintf("more than %d changed lines", c.MaxLines)
		r.stats()
	case err != nil:
		r.Why = "ran out of time reading the changed lines"
		r.stats()
	case c.Mode == ModeLines:
		r.lines(dir, c.Strict)
	}
	for i := range r.Files {
		r.Files[i].Path, _ = maskSecrets(r.Files[i].Path)
	}
	if c.Redact != nil {
		r.redact(c.Redact)
	}
	return r, nil
}

// redact applies redact to r's body, paths, hunk headers and the text of
// its changed lines.
func (r *Record) redact(redact func(string) string) {
	r.Body = redact(r.Body)
	for i := range r.Files {
		f := &r.Files[i]
		f.Path = redact(f.Path)
		for j, h := range f.Hunks {
			if changed(h) {
				f.Hunks[j] = h[:1] + redact(h[1:])
			} else {
				f.Hunks[j] = redact(h)
			}
		}
	}
}

// changed reports whether the hunk line h is a removed or added line.
func changed(h string) bool {
	return strings.HasPrefix(h, "+") || strings.HasPrefix(h, "-")
}

// Short abbreviates a SHA to 7 characters, as records keep it.
func Short(sha string) string {
	return sha[:min(len(sha), 7)]
}

// stats turns r into a stats record: no lines.
func (r *Record) stats() {
	r.Mode = ModeStats
	for i := range r.Files {
		r.Files[i].Hunks = nil
		r.Files[i].Comments = nil
	}
}

// lines filters the lines of a lines record: it skips the deleted files that
// were generated, leaves comments out and masks secrets, skipping a file
// with a secret when strict.
func (r *Record) lines(dir string, strict bool) {
	for i := range r.Files {
		f := &r.Files[i]
		if f.Skipped == "" && generatedHunks(f.Hunks) {
			f.Skipped, f.Hunks = SkipGenerated, nil
		}
		if f.Skipped != "" {
			continue
		}
		var n int
		var found bool
		var current []string
		if _, ok := languageOf(f.Path); ok && len(f.Hunks) > 0 {
			current = fileLines(dir, f.Path)
		}
		f.Hunks, n = stripComments(f.Path, f.Hunks, current)
		f.Hunks, found = maskHunks(f.Hunks)
		f.Comments = &n
		if strict && found {
			f.Skipped, f.Hunks, f.Comments = SkipSecret, nil, nil
		}
	}
}

// parser reads git show's output: the parents and body, then a numstat
// line per file, then each file's patch.
type parser struct {
	max     int
	dir     string
	exclude []string
	lines   bool // the patch is read: lines mode

	header     strings.Builder
	nuls       int // the NULs read in the header, which ends at the second
	headerDone bool
	body       string
	merge      bool
	files      []File
	counted    bool            // the numstat lines were all read
	file       int             // the file of the patch section being read, or -1 when unknown
	old        string          // the section's "---" path
	used       map[string]bool // the paths whose section was read
	add        int             // the lines left in the hunk being read
	del        int
	changed    int
	over       bool
}

var (
	numstatLine = regexp.MustCompile(`^(\d+|-)\t(\d+|-)\t(.+)$`)
)

// line reads one line of output and reports whether to read on.
func (p *parser) line(s string) bool {
	switch {
	case !p.headerDone:
		return p.headerLine(s)
	case p.add > 0 || p.del > 0:
		return p.changedLine(s)
	case strings.HasPrefix(s, "diff --git "):
		p.counted, p.file, p.old = true, -1, ""
	case p.counted && strings.HasPrefix(s, "--- "):
		p.old = sectionPath(s[4:], "a/")
	case p.counted && strings.HasPrefix(s, "+++ "):
		p.section(sectionPath(s[4:], "b/"))
	case strings.HasPrefix(s, "@@ "):
		p.hunk(s)
	case !p.counted:
		p.numstat(s)
	}
	return true
}

// headerLine reads a line of the parents and body, up to the second NUL.
func (p *parser) headerLine(s string) bool {
	p.header.WriteString(s + "\n")
	if p.nuls += strings.Count(s, "\x00"); p.nuls < 2 {
		return true
	}
	parts := strings.SplitN(p.header.String(), "\x00", 3)
	p.headerDone, p.file = true, -1
	p.merge = strings.Contains(strings.TrimSpace(parts[0]), " ")
	p.body = parts[1]
	return !p.merge
}

// numstat reads a file's line counts.
func (p *parser) numstat(s string) {
	m := numstatLine.FindStringSubmatch(s)
	if m == nil {
		if s == "" && len(p.files) > 0 {
			p.counted = true
		}
		return
	}
	add, _ := strconv.Atoi(m[1])
	del, _ := strconv.Atoi(m[2])
	f := File{Path: unquote(m[3]), Add: add, Del: del}
	f.Skipped = pathReason(f.Path, p.exclude)
	switch {
	case f.Skipped != "":
	case m[1] == "-":
		f.Skipped = SkipBinary
	case p.lines && generatedFile(p.dir, f.Path):
		f.Skipped = SkipGenerated
	}
	p.files = append(p.files, f)
}

// section matches the patch section to its file by path, the new one or
// the old for a deleted file. A path unknown or read before matches none.
func (p *parser) section(path string) {
	if path == "" {
		path = p.old
	}
	if p.used == nil {
		p.used = map[string]bool{}
	}
	for i, f := range p.files {
		if path != "" && f.Path == path && !p.used[path] {
			p.file, p.used[path] = i, true
			return
		}
	}
}

// sectionPath returns the path of a "---" or "+++" line's rest without
// prefix, or "" for /dev/null.
func sectionPath(rest, prefix string) string {
	path, ok := strings.CutPrefix(unquote(strings.TrimSuffix(rest, "\t")), prefix)
	if !ok {
		return ""
	}
	return path
}

// hunk starts a hunk of the current file.
func (p *parser) hunk(s string) {
	m := hunkRange.FindStringSubmatch(s)
	if m == nil {
		return
	}
	p.del, p.add = count(m[2]), count(m[4])
	if p.file < 0 {
		return
	}
	if f := &p.files[p.file]; f.Skipped == "" {
		f.Hunks = append(f.Hunks, s)
	}
}

// count reads a hunk header's line count, which is 1 when left out.
func count(s string) int {
	if s == "" {
		return 1
	}
	n, _ := strconv.Atoi(s)
	return n
}

// changedLine reads a line of the hunk and stops once past max.
func (p *parser) changedLine(s string) bool {
	switch {
	case strings.HasPrefix(s, "+"):
		p.add--
	case strings.HasPrefix(s, "-"):
		p.del--
	default:
		return true
	}
	if p.file < 0 {
		return true
	}
	f := &p.files[p.file]
	if f.Skipped != "" {
		return true
	}
	f.Hunks = append(f.Hunks, s)
	p.changed++
	p.over = p.changed > p.max
	return !p.over
}

// unquote returns a path git quoted, or path as it is.
func unquote(path string) string {
	if u, err := strconv.Unquote(path); err == nil && strings.HasPrefix(path, `"`) {
		return u
	}
	return path
}
