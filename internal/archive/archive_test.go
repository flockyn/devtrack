package archive

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
	outputs "github.com/flockyn/devtrack/test/mocks/output"
)

// repoFiles is a log repo across the turn of 2025: the ISO week of
// 29 December 2025 belongs to 2026.
var repoFiles = map[string]string{
	"logs/2025/2025_W52_Dec_22-Dec_26.md": "# W52\n",
	"logs/2025/2025_W01_Dec_30-Jan_03.md": "# W01\n",
	"logs/2026/2026_W01_Dec_29-Jan_02.md": "# 2026 W01\n",
	"events/2025/01/02.jsonl":             "{\"id\":\"a\"}\n",
	"events/2025/12/31.changes.json":      "{\"v\":1}\n",
	"events/2025/12/31.generated.md":      "- Review backlog\n",
	"events/2025/12/31.jsonl":             "{\"id\":\"b\"}\n",
	"events/2025/12/31.remote.jsonl":      "{\"id\":\"c\"}\n",
	"events/2026/01/02.jsonl":             "{\"id\":\"d\"}\n",
	".devtrack/prompt.md":                 "Merge it.\n",
}

// archived2025 is what the archive of 2025 holds, in order.
var archived2025 = []string{
	"logs/2025/2025_W01_Dec_30-Jan_03.md",
	"logs/2025/2025_W52_Dec_22-Dec_26.md",
	"events/2025/01/02.jsonl",
	"events/2025/12/31.changes.json",
	"events/2025/12/31.generated.md",
	"events/2025/12/31.jsonl",
	"events/2025/12/31.remote.jsonl",
}

// january is a time after the 2025 archive is due.
var january = time.Date(2026, 1, 20, 9, 0, 0, 0, time.UTC)

// newArchiver returns the remote of a log repo holding repoFiles and an
// archiver of a fresh clone of it with the default settings.
func newArchiver(t *testing.T) (remote string, a *Archiver) {
	t.Helper()
	fixtures.IsolateGit(t)
	remote = filepath.Join(t.TempDir(), "log.git")
	fixtures.Git(t, t.TempDir(), "init", "-q", "--bare", remote)
	seed := t.TempDir()
	fixtures.Git(t, seed, "clone", "-q", remote, ".")
	writeFiles(t, seed, repoFiles)
	fixtures.Git(t, seed, "add", "-A")
	fixtures.Git(t, seed, "commit", "-q", "-m", "seed")
	fixtures.Git(t, seed, "push", "-q", "origin", "HEAD")

	dir := t.TempDir()
	paths := platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}
	s := store.New(paths, time.UTC)
	cfg := config.LogRepo{Path: filepath.Join(dir, "log"), Remote: remote}
	return remote, &Archiver{
		Config: config.Default().Archive,
		Dir:    cfg.Path,
		Repo:   logrepo.New(cfg, s, paths.State),
		Store:  s,
	}
}

// remoteTree returns the files on the remote's default branch.
func remoteTree(t *testing.T, remote string) []string {
	t.Helper()
	return strings.Split(fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD"), "\n")
}

// zipEntries returns the names in the zip at path on the remote.
func zipEntries(t *testing.T, remote, path string) []string {
	t.Helper()
	b := []byte(fixtures.Git(t, remote, "show", "HEAD:"+path))
	r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	require.NoError(t, err)
	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	return names
}

func TestRunArchivesTheYearAndRemovesTheOriginals(t *testing.T) {
	remote, a := newArchiver(t)

	plan, err := a.Run(t.Context(), 2025, january)

	require.NoError(t, err)
	assert.Equal(t, Plan{Year: 2025, Zip: "archive/2025.zip", Files: archived2025, Remove: archived2025}, plan)
	assert.Equal(t, "chore: archive 2025", fixtures.Git(t, remote, "log", "-1", "--format=%s"))
	assert.Equal(t, []string{
		".devtrack/prompt.md", "archive/2025.zip", "events/2026/01/02.jsonl", "logs/2026/2026_W01_Dec_29-Jan_02.md",
	}, remoteTree(t, remote))
	assert.Equal(t, archived2025, zipEntries(t, remote, "archive/2025.zip"))
	assert.NoDirExists(t, filepath.Join(a.Dir, "logs", "2025"))
	assert.NoDirExists(t, filepath.Join(a.Dir, "events", "2025"))
}

func TestRunKeepsTheOriginalsWhenTheZipIsCorrupt(t *testing.T) {
	remote, a := newArchiver(t)
	a.zip = func(dir string, files []string) ([]byte, error) {
		b, err := zipFiles(dir, files)
		require.NoError(t, err)
		corrupt(t, b, files[0])
		return b, nil
	}

	_, err := a.Run(t.Context(), 2025, january)

	require.ErrorIs(t, err, ErrCorrupt)
	for _, f := range archived2025 {
		assert.FileExists(t, filepath.Join(a.Dir, filepath.FromSlash(f)))
	}
	assert.NoFileExists(t, filepath.Join(a.Dir, "archive", "2025.zip"), "a later run tries again")
	assert.Equal(t, "seed", fixtures.Git(t, remote, "log", "-1", "--format=%s"))
}

func TestRunDoesNothingForAnArchivedYear(t *testing.T) {
	remote, a := newArchiver(t)
	_, err := a.Run(t.Context(), 2025, january)
	require.NoError(t, err)
	head := fixtures.Git(t, remote, "rev-parse", "HEAD")

	_, err = a.Run(t.Context(), 2025, january)

	require.ErrorIs(t, err, ErrArchived)
	assert.Equal(t, head, fixtures.Git(t, remote, "rev-parse", "HEAD"))
}

func TestRunRefusesAYearWhoseLastWeekIsNotOver(t *testing.T) {
	remote, a := newArchiver(t)

	_, err := a.Run(t.Context(), 2025, time.Date(2025, 12, 28, 23, 0, 0, 0, time.UTC))

	require.ErrorIs(t, err, ErrNotOver)
	assert.Equal(t, "seed", fixtures.Git(t, remote, "log", "-1", "--format=%s"))
}

// archivingOutput is an output that also takes archives.
type archivingOutput struct {
	*outputs.MockOutput
	*outputs.MockArchiver
}

func TestRunSendsTheZipToTheOutputsThatArchive(t *testing.T) {
	_, a := newArchiver(t)
	o := archivingOutput{outputs.NewMockOutput(t), outputs.NewMockArchiver(t)}
	a.Outputs = []output.Output{outputs.NewMockOutput(t), o}
	o.MockArchiver.EXPECT().Archive(mock.Anything, mock.Anything).Return(nil).Once()

	_, err := a.Run(t.Context(), 2025, january)

	require.NoError(t, err)
	require.Len(t, o.MockArchiver.Calls, 1)
	got := o.MockArchiver.Calls[0].Arguments.Get(1).(output.Archive)
	assert.Equal(t, 2025, got.Year)
	assert.Equal(t, "archive/2025.zip", got.Path)
	assert.Equal(t, len(archived2025), got.Files)
	zipped, err := os.ReadFile(filepath.Join(a.Dir, "archive", "2025.zip"))
	require.NoError(t, err)
	assert.Equal(t, zipped, got.Content)
}

func TestRunKeepsTheZipFromTheOutputsWhenSendToOutputsIsOff(t *testing.T) {
	_, a := newArchiver(t)
	a.Config.SendToOutputs = false
	a.Outputs = []output.Output{archivingOutput{outputs.NewMockOutput(t), outputs.NewMockArchiver(t)}}

	_, err := a.Run(t.Context(), 2025, january)

	require.NoError(t, err)
}

func TestRunDeletesPushedLocalDaysOlderThanTheRetention(t *testing.T) {
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 9, 0, 0, 0, time.UTC) }
	tests := []struct {
		name      string
		retention int
		deleted   []time.Time
	}{
		{"delete once pushed", 0, []time.Time{day(2025, 11, 1), day(2025, 12, 20)}},
		{"keep 35 days", 35, []time.Time{day(2025, 11, 1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, a := newArchiver(t)
			a.Config.LocalRetention = tt.retention
			pushed := []time.Time{day(2025, 11, 1), day(2025, 12, 20), day(2026, 1, 15)}
			hourAgo := time.Now().Add(-time.Hour)
			for _, d := range pushed {
				require.NoError(t, a.Store.Append(t.Context(), event.Event{Type: event.Note, Time: d, Kind: "work", Text: "x"}))
				require.NoError(t, os.Chtimes(a.Store.Path(d), hourAgo, hourAgo))
			}
			require.NoError(t, a.Repo.Sync(t.Context(), day(2026, 1, 15)))
			unpushed := day(2025, 12, 21)
			require.NoError(t, a.Store.Append(t.Context(), event.Event{Type: event.Note, Time: unpushed, Kind: "work", Text: "y"}))

			plan, err := a.Run(t.Context(), 2025, january)

			require.NoError(t, err)
			var want []time.Time
			for _, d := range tt.deleted {
				want = append(want, d.Truncate(24*time.Hour))
				assert.NoFileExists(t, a.Store.Path(d))
			}
			assert.Equal(t, want, plan.Local)
			for _, d := range append(pushed, unpushed) {
				if !slices.Contains(tt.deleted, d) {
					assert.FileExists(t, a.Store.Path(d))
				}
			}
		})
	}
}

func TestRunDeletesALocalDayTheLogRepoHoldsThoughItChangedSinceTheSync(t *testing.T) {
	_, a := newArchiver(t)
	day := time.Date(2025, 12, 20, 9, 0, 0, 0, time.UTC)
	require.NoError(t, a.Store.Append(t.Context(), event.Event{Type: event.Note, Time: day, Kind: "work", Text: "x"}))
	require.NoError(t, a.Repo.Sync(t.Context(), time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)))
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(a.Store.Path(day), later, later))

	plan, err := a.Run(t.Context(), 2025, january)

	require.NoError(t, err)
	assert.Equal(t, []time.Time{day.Truncate(24 * time.Hour)}, plan.Local)
	assert.NoFileExists(t, a.Store.Path(day))
}

func TestAutoDeletesTheLocalDaysOfAnArchivedYearOnceOlderThanTheRetention(t *testing.T) {
	_, a := newArchiver(t)
	a.Config.LocalRetention = 35
	day := time.Date(2025, 12, 20, 9, 0, 0, 0, time.UTC)
	require.NoError(t, a.Store.Append(t.Context(), event.Event{Type: event.Note, Time: day, Kind: "work", Text: "x"}))
	hourAgo := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(a.Store.Path(day), hourAgo, hourAgo))
	require.NoError(t, a.Repo.Sync(t.Context(), time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)))
	_, err := a.Auto(t.Context(), january)
	require.NoError(t, err)
	require.FileExists(t, a.Store.Path(day), "within the retention")

	_, err = a.Auto(t.Context(), january.AddDate(0, 0, 10))

	require.NoError(t, err)
	assert.NoFileExists(t, a.Store.Path(day))
}

func TestAutoArchivesThePreviousYearOnceItIsDue(t *testing.T) {
	tests := []struct {
		name     string
		now      time.Time
		disabled bool
		want     string // the remote's last commit
	}{
		{"within the grace", time.Date(2026, 1, 4, 9, 0, 0, 0, time.UTC), false, "seed"},
		{"after the grace", january, false, "chore: archive 2025"},
		{"disabled", january, true, "seed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			remote, a := newArchiver(t)
			a.Config.Enabled = !tt.disabled

			_, err := a.Auto(t.Context(), tt.now)
			require.NoError(t, err)

			assert.Equal(t, tt.want, fixtures.Git(t, remote, "log", "-1", "--format=%s"))
		})
	}
}

func TestAutoDoesNothingOnceTheYearIsArchived(t *testing.T) {
	remote, a := newArchiver(t)
	_, err := a.Auto(t.Context(), january)
	require.NoError(t, err)
	head := fixtures.Git(t, remote, "rev-parse", "HEAD")

	plan, err := a.Auto(t.Context(), january.AddDate(0, 0, 1))

	require.NoError(t, err)
	assert.Zero(t, plan)

	assert.Equal(t, head, fixtures.Git(t, remote, "rev-parse", "HEAD"))
}
