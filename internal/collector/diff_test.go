package collector

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/test/fixtures"
)

func TestDiffModePicksTheMostSpecificOverride(t *testing.T) {
	home := mkdirs(t, t.TempDir(), "code/work/api", "code/oss/lib", "elsewhere/tool")
	work := filepath.Join(home, "code", "work", "api")
	oss := filepath.Join(home, "code", "oss", "lib")
	other := filepath.Join(home, "elsewhere", "tool")
	s := Scope{Home: home}
	d := config.Diffs{Mode: "off", Override: []config.DiffOverride{
		{Host: "gitlab.example.com", Mode: "stats"},
		{Path: "~/code/**", Mode: "stats"},
		{Path: "~/code/oss/**", Mode: "lines"},
	}}
	tests := map[string]struct {
		dir, remote, mode, why string
	}{
		"default":           {other, "https://github.example.com/me/tool.git", "off", "diffs.mode"},
		"folder":            {work, "", "stats", `diffs.override path "~/code/**"`},
		"longer folder":     {oss, "git@gitlab.example.com:me/lib.git", "lines", `diffs.override path "~/code/oss/**"`},
		"host":              {filepath.Join(t.TempDir(), "x"), "git@gitlab.example.com:team/x.git", "stats", `diffs.override host "gitlab.example.com"`},
		"host by URL":       {filepath.Join(t.TempDir(), "y"), "https://GitLab.example.com:8443/team/y.git", "stats", `diffs.override host "gitlab.example.com"`},
		"folder beats host": {work, "git@gitlab.example.com:team/api.git", "stats", `diffs.override path "~/code/**"`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mode, why := s.DiffMode(d, tt.dir, tt.remote)
			assert.Equal(t, tt.mode, mode)
			assert.Equal(t, tt.why, why)
		})
	}
}

// diffCapturer returns a capturer recording identity under root with diffs
// in mode.
func diffCapturer(root, mode string) Capturer {
	c := newCapturer(root)
	c.Diffs = config.Diffs{Mode: mode, MaxLines: 400}
	return c
}

func TestDiffRecordsACommit(t *testing.T) {
	root, repo := newRepo(t)
	commitFile(t, repo, "login.go")
	c := diffCapturer(root, "stats")
	evs := capture(t, c, repo, Hook{Name: "post-commit"})

	r, err := c.Diff(context.Background(), repo, evs)

	require.NoError(t, err)
	require.NotNil(t, r)
	assert.Equal(t, diffs.Record{V: 1, Repo: "app", SHA: evs[0].SHA[:7], Mode: "stats", Why: "diffs.mode",
		Files: []diffs.File{{Path: "login.go", Add: 1}}}, *r)
}

func TestDiffRecordsAnAmendButNoRebaseOrMerge(t *testing.T) {
	root, repo := newRepo(t)
	commitFile(t, repo, "login.go")
	old := fixtures.Git(t, repo, "rev-parse", "HEAD")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "login.go"), []byte("changed\n"), 0o644))
	fixtures.Git(t, repo, "commit", "-q", "-a", "--amend", "-m", "Amended")
	sha := fixtures.Git(t, repo, "rev-parse", "HEAD")
	c := diffCapturer(root, "lines")
	in := strings.NewReader(old + " " + sha + "\n")

	amend := capture(t, c, repo, Hook{Name: "post-rewrite", Args: []string{"amend"}, Stdin: in})
	r, err := c.Diff(context.Background(), repo, amend)
	require.NoError(t, err)
	require.NotNil(t, r)
	assert.Equal(t, sha[:7], r.SHA)

	for name, evs := range map[string][]event.Event{
		"rebase": {{Type: event.Rewrite, Text: "rebase", SHA: sha, Repo: "app"}},
		"merge":  {{Type: event.Merge, SHA: sha, Repo: "app"}},
		"none":   nil,
	} {
		r, err := c.Diff(context.Background(), repo, evs)
		assert.NoError(t, err, name)
		assert.Nil(t, r, name)
	}
}

func TestDiffRedactsBodyPathsAndLines(t *testing.T) {
	root, repo := newRepo(t)
	require.NoError(t, os.WriteFile(filepath.Join(repo, "customer-42.go"), []byte("package x\n\nvar id = \"customer-42\"\n"), 0o644))
	fixtures.Git(t, repo, "add", "-A")
	fixtures.Git(t, repo, "commit", "-q", "-m", "Add customer", "-m", "For customer-42.")
	c := diffCapturer(root, "lines")
	var err error
	c.Redact, err = NewRedactor([]string{`customer-\d+`})
	require.NoError(t, err)
	evs := capture(t, c, repo, Hook{Name: "post-commit"})

	r, err := c.Diff(context.Background(), repo, evs)

	require.NoError(t, err)
	require.NotNil(t, r)
	assert.Equal(t, "For [REDACTED].", r.Body)
	require.Len(t, r.Files, 1)
	assert.Equal(t, "[REDACTED].go", r.Files[0].Path)
	assert.Equal(t, []string{"@@ -0,0 +1,3 @@", "+package x", "+", "+var id = \"[REDACTED]\""}, r.Files[0].Hunks)
}

func TestDiffOffRecordsNothing(t *testing.T) {
	root, repo := newRepo(t)
	commitFile(t, repo, "login.go")
	c := diffCapturer(root, "off")
	evs := capture(t, c, repo, Hook{Name: "post-commit"})

	r, err := c.Diff(context.Background(), repo, evs)

	require.NoError(t, err)
	assert.Nil(t, r)
}
