package diffs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// newRepo isolates Git and returns a new repository with one commit of a
// Go file.
func newRepo(t *testing.T) string {
	t.Helper()
	fixtures.IsolateGit(t)
	dir := t.TempDir()
	fixtures.Git(t, dir, "init", "-q", "-b", "main")
	commit(t, dir, map[string]string{"session.go": sessionV1}, "Add the session")
	return dir
}

// commit writes files under dir and commits them with message, returning
// the new HEAD.
func commit(t *testing.T, dir string, files map[string]string, message ...string) string {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	fixtures.Git(t, dir, "add", "-A")
	args := []string{"commit", "-q"}
	for _, m := range message {
		args = append(args, "-m", m)
	}
	fixtures.Git(t, dir, args...)
	return fixtures.Git(t, dir, "rev-parse", "HEAD")
}

const sessionV1 = `package auth

func (s *Session) Refresh() error {
	return s.renew(s.token)
}
`

const sessionV2 = `package auth

func (s *Session) Refresh() error {
	if s.token == nil {
		return ErrSignedOut
	}
	return s.renew(s.token)
}
`

func capture(t *testing.T, c Capturer, dir, sha string) *Record {
	t.Helper()
	r, err := c.Capture(context.Background(), dir, sha)
	require.NoError(t, err)
	return r
}

func TestCaptureStatsRecordsBodyPathsAndCounts(t *testing.T) {
	dir := newRepo(t)
	sha := commit(t, dir, map[string]string{"session.go": sessionV2, "go.mod": "module x\n"},
		"fix: sign out without a token", "Sign out when the token is gone.")

	r := capture(t, Capturer{Mode: ModeStats, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	assert.Equal(t, Record{V: 1, SHA: sha[:7], Mode: ModeStats, Body: "Sign out when the token is gone.", Files: []File{
		{Path: "go.mod", Add: 1},
		{Path: "session.go", Add: 3},
	}}, *r)
}

func TestCaptureLinesRecordsChangedLinesWithoutContext(t *testing.T) {
	dir := newRepo(t)
	sha := commit(t, dir, map[string]string{"session.go": sessionV2}, "fix: sign out without a token")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	assert.Equal(t, ModeLines, r.Mode)
	assert.Empty(t, r.Body)
	zero := 0
	assert.Equal(t, []File{{Path: "session.go", Add: 3, Comments: &zero, Hunks: []string{
		"@@ -3,0 +4,3 @@ func (s *Session) Refresh() error {",
		"+\tif s.token == nil {",
		"+\t\treturn ErrSignedOut",
		"+\t}",
	}}}, r.Files)
}

func TestCaptureLinesKeepsRemovedLinesThatLookLikeHeaders(t *testing.T) {
	dir := newRepo(t)
	commit(t, dir, map[string]string{"list.csv": "-- a\nb\n"}, "add")
	sha := commit(t, dir, map[string]string{"list.csv": "b\n"}, "drop")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	require.Len(t, r.Files, 1)
	assert.Equal(t, []string{"@@ -1 +0,0 @@", "--- a"}, r.Files[0].Hunks)
}

func TestCaptureOverMaxLinesFallsBackToStats(t *testing.T) {
	dir := newRepo(t)
	sha := commit(t, dir, map[string]string{"session.go": sessionV2, "big.go": strings.Repeat("x\n", 50)}, "grow")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 10}, dir, sha)

	require.NotNil(t, r)
	assert.Equal(t, ModeStats, r.Mode)
	assert.Equal(t, "more than 10 changed lines", r.Why)
	assert.Equal(t, []File{{Path: "big.go", Add: 50}, {Path: "session.go", Add: 3}}, r.Files)
}

func TestCaptureRecordsNothingForAMerge(t *testing.T) {
	dir := newRepo(t)
	fixtures.Git(t, dir, "checkout", "-q", "-b", "side")
	commit(t, dir, map[string]string{"a.go": "package a\n"}, "side")
	fixtures.Git(t, dir, "checkout", "-q", "main")
	commit(t, dir, map[string]string{"b.go": "package b\n"}, "main")
	fixtures.Git(t, dir, "merge", "-q", "--no-edit", "side")
	sha := fixtures.Git(t, dir, "rev-parse", "HEAD")

	assert.Nil(t, capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha))
}

func TestCaptureOffRecordsNothing(t *testing.T) {
	dir := newRepo(t)
	sha := commit(t, dir, map[string]string{"session.go": sessionV2}, "fix")
	assert.Nil(t, capture(t, Capturer{Mode: ModeOff, MaxLines: 400}, dir, sha))
}

func TestCaptureFailsOutsideARepository(t *testing.T) {
	fixtures.IsolateGit(t)
	_, err := Capturer{Mode: ModeStats, MaxLines: 400}.Capture(context.Background(), t.TempDir(), "HEAD")
	assert.Error(t, err)
}

func TestCaptureOutOfTimeRecordsNothing(t *testing.T) {
	dir := newRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()
	r, err := Capturer{Mode: ModeLines, MaxLines: 400}.Capture(ctx, dir, "HEAD")
	assert.Nil(t, r)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestCaptureMatchesEachSectionToItsFileAcrossATypeChange(t *testing.T) {
	dir := newRepo(t)
	pw := "db_pass" + "word: "
	commit(t, dir, map[string]string{"a.go": "package a\n", "a.secret.yaml": pw + "old\n", "b.go": "package b\n"}, "add")
	require.NoError(t, os.Remove(filepath.Join(dir, "a.go")))
	if err := os.Symlink("b.go", filepath.Join(dir, "a.go")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	sha := commit(t, dir, map[string]string{"a.secret.yaml": pw + "new\nother: 1\n", "b.go": "package b\n\nvar x = 1\n"}, "swap")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	require.Len(t, r.Files, 3)
	assert.Equal(t, "a.secret.yaml", r.Files[1].Path)
	assert.Empty(t, r.Files[1].Hunks)
	assert.Equal(t, "b.go", r.Files[2].Path)
	assert.Equal(t, []string{"@@ -1,0 +2,2 @@ package b", "+", "+var x = 1"}, r.Files[2].Hunks)
	for _, h := range r.Files[0].Hunks {
		assert.NotContains(t, h, "word")
	}
}

func TestCaptureKeepsEachFilesLinesAcrossARename(t *testing.T) {
	dir := newRepo(t)
	commit(t, dir, map[string]string{"old.go": "package a\n\nvar y = 2\n"}, "add")
	fixtures.Git(t, dir, "mv", "old.go", "keys.secret.go")
	sha := commit(t, dir, map[string]string{"z.go": "package z\n"}, "rename")

	r := capture(t, Capturer{Mode: ModeLines, MaxLines: 400}, dir, sha)

	require.NotNil(t, r)
	require.Len(t, r.Files, 3)
	assert.Equal(t, File{Path: "keys.secret.go", Add: 3, Skipped: SkipSecretFile}, r.Files[0])
	assert.Equal(t, "old.go", r.Files[1].Path)
	assert.Equal(t, []string{"@@ -1,3 +0,0 @@", "-package a", "-", "-var y = 2"}, r.Files[1].Hunks)
	assert.Equal(t, []string{"@@ -0,0 +1 @@", "+package z"}, r.Files[2].Hunks)
}
