package diffs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStripCommentsLeavesOutCommentOnlyLines(t *testing.T) {
	tests := map[string]struct {
		path     string
		hunks    []string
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
		"python": {path: "app/views.py", hunks: []string{
			"@@ -10,0 +10,8 @@",
			"+def refresh(session):",
			"+    \"\"\"Renew the session.",
			"+",
			"+    Signs out without a token.",
			"+    \"\"\"",
			"+    '''One line.'''",
			"+    # check the token",
			"+    return renew(session)  # renew it",
		}, want: []string{
			"@@ -10,0 +10,8 @@",
			"+def refresh(session):",
			"+    return renew(session)",
		}, comments: 6},
		"javascript": {path: "web/src/login.jsx", hunks: []string{
			"@@ -3,0 +3,3 @@",
			"+// TODO: tidy",
			"+const url = 'a//b'; // the path",
			"+/* eslint-disable */",
		}, want: []string{"@@ -3,0 +3,3 @@", "+const url = 'a//b';"}, comments: 2},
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
		}, want: []string{"@@ -9,0 +9 @@", "+x := 1"}, comments: 2},
		"unknown language": {path: "data.csv", hunks: []string{"@@ -1,0 +1 @@", "+// not a comment here"},
			want: []string{"@@ -1,0 +1 @@", "+// not a comment here"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, n := stripComments(tt.path, tt.hunks)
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
