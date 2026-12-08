package diffs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// filler returns n lines of code to stand before a hunk in a file.
func filler(n int, line string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = line
	}
	return out
}

// added returns the lines hunks add, without their "+".
func added(hunks []string) []string {
	var out []string
	for _, h := range hunks {
		if strings.HasPrefix(h, "+") {
			out = append(out, h[1:])
		}
	}
	return out
}

func TestStripCommentsLeavesOutCommentOnlyLines(t *testing.T) {
	pyHunks := []string{
		"@@ -9,0 +10,8 @@",
		"+def refresh(session):",
		"+    \"\"\"Renew the session.",
		"+",
		"+    Signs out without a token.",
		"+    \"\"\"",
		"+    '''One line.'''",
		"+    # check the token",
		"+    return renew(session)  # renew it",
	}
	jsHunks := []string{
		"@@ -2,0 +3,3 @@",
		"+// TODO: tidy",
		"+const url = 'a//b'; // the path",
		"+/* eslint-disable */",
	}
	tests := map[string]struct {
		path     string
		hunks    []string
		current  []string
		want     []string
		comments int
	}{
		"go": {path: "session.go", hunks: []string{
			"@@ -1,2 +1,9 @@",
			"-// Old note.",
			"-\treturn s.renew(s.token)",
			"+// Refresh renews the session.",
			"+/*",
			"+ * Block of text.",
			"+ */",
			"+/** Docblock on one line. */",
			"+\tif s.token == nil { // no token yet",
			"+\t\treturn ErrSignedOut /* signed out */",
			"+\t}",
			"+\turl := \"https://example.com//x\" // keep the URL",
		}, want: []string{
			"@@ -1,2 +1,9 @@",
			"-\treturn s.renew(s.token)",
			"+\tif s.token == nil {",
			"+\t\treturn ErrSignedOut",
			"+\t}",
			"+\turl := \"https://example.com//x\"",
		}, comments: 6},
		"python": {path: "app/views.py", hunks: pyHunks, current: append(filler(9, "x = 0"), added(pyHunks)...), want: []string{
			"@@ -9,0 +10,8 @@",
			"+def refresh(session):",
			"+    return renew(session)",
		}, comments: 6},
		"javascript": {path: "web/src/login.jsx", hunks: jsHunks, current: append(filler(2, "let x = 0;"), added(jsHunks)...),
			want: []string{"@@ -2,0 +3,3 @@", "+const url = 'a//b';"}, comments: 2},
		"sql": {path: "db/report.sql", hunks: []string{
			"@@ -1,0 +1,3 @@",
			"+-- monthly totals",
			"+select sum(amount) from orders -- paid only",
			"+where note <> '--';",
		}, want: []string{"@@ -1,0 +1,3 @@", "+select sum(amount) from orders", "+where note <> '--';"}, comments: 1},
		"html": {path: "web/index.html", hunks: []string{
			"@@ -1,0 +1,5 @@",
			"+<!-- header -->",
			"+<!--",
			"+  old menu",
			"+-->",
			"+<nav>Menu</nav> <!-- main -->",
		}, want: []string{"@@ -1,0 +1,5 @@", "+<nav>Menu</nav>"}, comments: 4},
		"a hunk of comments only is dropped": {path: "a.go", hunks: []string{
			"@@ -1 +1 @@", "-// a", "+// b", "@@ -9,0 +9 @@", "+x := 1",
		}, current: append(append([]string{"// b"}, filler(7, "y := 0")...), "x := 1"),
			want: []string{"@@ -9,0 +9 @@", "+x := 1"}, comments: 2},
		"unknown language": {path: "data.csv", hunks: []string{"@@ -1,0 +1 @@", "+// not a comment here"},
			want: []string{"@@ -1,0 +1 @@", "+// not a comment here"}},
		"a changed line inside a block comment": {path: "doc.go", hunks: []string{
			"@@ -4 +4 @@", "-Package foo is old.", "+Package foo talks to the billing API.",
		}, current: []string{"package foo", "", "/*", "Package foo talks to the billing API.", "More text.", "*/", "func F() {}"},
			comments: 2},
		"a changed line inside a docstring": {path: "a.py", hunks: []string{
			"@@ -3,0 +4 @@", "+    which talks to the billing API.",
		}, current: []string{"def f():", `    """Sum up.`, "", "    which talks to the billing API.", `    """`, "    return 1"},
			comments: 1},
		"a line continuing a multiplication": {path: "area.js", hunks: []string{"@@ -1,0 +2 @@", "+  * height;"},
			current: []string{"const area = width", "  * height;"},
			want:    []string{"@@ -1,0 +2 @@", "+  * height;"}},
		"a triple-quoted string in a call": {path: "q.py", hunks: []string{
			"@@ -0,0 +1,5 @@", "+cursor.execute(", `+    """`, "+    SELECT name FROM users", `+    """`, "+)",
		}, want: []string{"@@ -0,0 +1,5 @@", "+cursor.execute(", `+    """`, "+    SELECT name FROM users", `+    """`, "+)"}},
		"lua": {path: "init.lua", hunks: []string{
			"@@ -0,0 +1,4 @@", "+--[[", "+  old notes", "+]]", "+local x = 1 -- one",
		}, want: []string{"@@ -0,0 +1,4 @@", "+local x = 1"}, comments: 3},
		"php": {path: "a.php", hunks: []string{
			"@@ -0,0 +1,3 @@", "+# a note", "+$x = 1; # one", "+#[Attribute]",
		}, want: []string{"@@ -0,0 +1,3 @@", "+$x = 1;", "+#[Attribute]"}, comments: 1},
		"vue": {path: "App.vue", hunks: []string{
			"@@ -0,0 +1,5 @@", `+<a href="https://x.example.com">x</a>`, "+<script>", "+// the user's name", "+const n = 1 /* one */", "+<!-- old -->",
		}, want: []string{"@@ -0,0 +1,5 @@", `+<a href="https://x.example.com">x</a>`, "+<script>", "+const n = 1"}, comments: 2},
		"svelte": {path: "App.svelte", hunks: []string{"@@ -0,0 +1,2 @@", "+let n = 1; // one", "+// two"},
			want: []string{"@@ -0,0 +1,2 @@", "+let n = 1;"}, comments: 1},
		"a line of unknown state in a file with block comments": {path: "doc.go", hunks: []string{
			"@@ -4 +4 @@", "-Package foo is old.", "+Package foo talks to the billing API.",
		}, comments: 2},
		"an unknown state settled by a block's end": {path: "doc.go", hunks: []string{
			"@@ -9,0 +10,3 @@", "+more text", "+*/", "+x := 1",
		}, want: []string{"@@ -9,0 +10,3 @@", "+x := 1"}, comments: 2},
		"a working tree that differs leaves the state unknown": {path: "doc.go", hunks: []string{
			"@@ -4 +4 @@", "-Package foo is old.", "+Package foo talks to the billing API.",
		}, current: []string{"package foo", "", "x := 1", "y := 2"}, comments: 2},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, n := stripComments(tt.path, tt.hunks, tt.current)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.comments, n)
		})
	}
}

func TestCaptureOfACommentOnlyCommitKeepsPathsCountsAndComments(t *testing.T) {
	dir := newRepo(t)
	sha := commit(t, dir, map[string]string{"session.go": "// Package auth signs users in.\n" + sessionV1}, "docs: describe auth")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	one := 1
	assert.Equal(t, []File{{Path: "session.go", Add: 1, Comments: &one}}, r.Files)
}

func TestCaptureLeavesOutALineChangedInsideABlockComment(t *testing.T) {
	dir := newRepo(t)
	doc := "package foo\n\n/*\nPackage foo is %s.\nMore text.\n*/\nfunc F() {}\n"
	commit(t, dir, map[string]string{"doc.go": strings.Replace(doc, "%s", "old", 1)}, "add")
	sha := commit(t, dir, map[string]string{"doc.go": strings.Replace(doc, "%s", "new", 1)}, "reword")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	two := 2
	assert.Equal(t, []File{{Path: "doc.go", Add: 1, Del: 1, Comments: &two}}, r.Files)
}

func TestCaptureLeavesOutALineOfUnknownStateWhenTheWorkingTreeDiffers(t *testing.T) {
	dir := newRepo(t)
	doc := "package foo\n\n/*\nPackage foo is %s.\nMore text.\n*/\nfunc F() {}\n"
	commit(t, dir, map[string]string{"doc.go": strings.Replace(doc, "%s", "old", 1)}, "add")
	sha := commit(t, dir, map[string]string{"doc.go": strings.Replace(doc, "%s", "new", 1)}, "reword")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doc.go"), []byte("package foo\n"), 0o644))

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	two := 2
	assert.Equal(t, []File{{Path: "doc.go", Add: 1, Del: 1, Comments: &two}}, r.Files)
}
