package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
)

func TestDiffsPrintsTheDaysRecordsAsPushedAndWhyEachModeApplied(t *testing.T) {
	s := useNotes(t, "")
	ctx := context.Background()
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, jakarta)
	commit := func(repo, sha string) event.Event {
		return event.Event{Type: event.Commit, Time: at, Repo: repo, SHA: sha, Subject: "Change", Branch: "main"}
	}
	require.NoError(t, s.Append(ctx, commit("api", "aaaaaaaaaa"), commit("api", "bbbbbbbbbb"), commit("web", "cccccccccc")))
	zero := 0
	require.NoError(t, s.AppendDiffs(ctx, at,
		diffs.Record{V: 1, Repo: "api", SHA: "aaaaaaa", Mode: "lines", Body: "Sign out.", Why: `diffs.override path "~/code/**"`,
			Files: []diffs.File{{Path: "a.go", Add: 1, Comments: &zero, Hunks: []string{"@@ -0,0 +1 @@", "+x := 1"}}}},
		diffs.Record{V: 1, Repo: "api", SHA: "bbbbbbb", Mode: "stats", Why: `diffs.override path "~/code/**"; more than 400 changed lines`,
			Files: []diffs.File{{Path: "b.go", Add: 900}}},
	))

	out, err := run(t, "dev", "diffs", "--date", "2026-12-01")

	require.NoError(t, err)
	assert.Equal(t, `{"v":1,"repo":"api","sha":"aaaaaaa","mode":"lines","body":"Sign out.","files":[{"path":"a.go","add":1,"del":0,"comments":0,"hunks":["@@ -0,0 +1 @@","+x := 1"]}]}
{"v":1,"repo":"api","sha":"bbbbbbb","mode":"stats","body":"","files":[{"path":"b.go","add":900,"del":0}]}

api aaaaaaa: lines, by diffs.override path "~/code/**"
api bbbbbbb: stats, by diffs.override path "~/code/**"; more than 400 changed lines
web: no record for 1 commit: diffs off for this repo
`, out)
}

func TestDiffsTellsAFailedCaptureFromDiffsOff(t *testing.T) {
	s := useNotes(t, "")
	ctx := context.Background()
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, jakarta)
	commit := func(repo, sha string) event.Event {
		return event.Event{Type: event.Commit, Time: at, Repo: repo, SHA: sha, Subject: "Change", Branch: "main"}
	}
	require.NoError(t, s.Append(ctx, commit("api", "aaaaaaaaaa"), commit("web", "cccccccccc"), commit("web", "dddddddddd")))
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(paths.State, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(paths.State, "hook.log"),
		[]byte("2026-12-01T09:30:01+07:00 post-commit: changes of ccccccc: context deadline exceeded\n"), 0o600))

	out, err := run(t, "dev", "diffs", "--date", "2026-12-01")

	require.NoError(t, err)
	assert.Equal(t, "\napi: no record for 1 commit: diffs off for this repo\n"+
		"web: no record for 1 commit: diffs off for this repo\n"+
		"web: no record for 1 commit: the capture failed (see the hook log)\n", out)
}

func TestDiffsOnADayWithoutCommits(t *testing.T) {
	useNotes(t, "")
	out, err := run(t, "dev", "diffs", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.Equal(t, "No commits on 2026-12-01\n", out)
}
