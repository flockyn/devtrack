package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/diffs"
)

func TestDiffsPathIsNextToTheDayFile(t *testing.T) {
	paths := testPaths(t)
	s := New(paths, jakarta)
	assert.Equal(t, filepath.Join(paths.Data, "events", "2026", "12", "01.diffs.jsonl"), s.DiffsPath(at(1, 23, 30)))
}

func TestAppendDiffsThenReadThem(t *testing.T) {
	ctx := context.Background()
	s := New(testPaths(t), jakarta)
	a := diffs.Record{V: 1, Repo: "api", SHA: "aaaaaaa", Mode: "stats", Files: []diffs.File{{Path: "a.go", Add: 1}}}
	b := diffs.Record{V: 1, Repo: "api", SHA: "bbbbbbb", Mode: "stats", Files: []diffs.File{}}

	require.NoError(t, s.AppendDiffs(ctx, at(1, 9, 0), a))
	require.NoError(t, s.AppendDiffs(ctx, at(1, 17, 0), b))

	got, err := s.Diffs(ctx, at(1, 12, 0))
	require.NoError(t, err)
	assert.Equal(t, []diffs.Record{a, b}, got)
	assert.Len(t, fileLines(t, s.DiffsPath(at(1, 0, 0))), 2)
	none, err := s.Diffs(ctx, at(2, 12, 0))
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestDayFilesLeaveTheDiffsFileOut(t *testing.T) {
	ctx := context.Background()
	s := New(testPaths(t), jakarta)
	require.NoError(t, s.AppendDiffs(ctx, at(1, 9, 0), diffs.Record{V: 1, Repo: "api", SHA: "aaaaaaa"}))
	days, err := s.Days(ctx, at(1, 0, 0), at(2, 0, 0))
	require.NoError(t, err)
	assert.Empty(t, days)
}

func TestRemoveDeletesTheDiffsFileToo(t *testing.T) {
	ctx := context.Background()
	s := New(testPaths(t), jakarta)
	require.NoError(t, s.Append(ctx, newCommit("aaaaaaa", at(1, 9, 0))))
	require.NoError(t, s.AppendDiffs(ctx, at(1, 9, 0), diffs.Record{V: 1, Repo: "app", SHA: "aaaaaaa"}))

	require.NoError(t, s.Remove(ctx, at(1, 9, 0)))

	_, err := os.Stat(s.DiffsPath(at(1, 9, 0)))
	assert.True(t, os.IsNotExist(err))
}
