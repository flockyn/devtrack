package logrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/gitx"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

// Repo syncs a store's events with a log repository.
type Repo struct {
	Settings map[string][]byte   // published under .devtrack/ by path on each sync
	Changes  *Changes            // written with the next Write; nil writes none
	Archived func(year int) bool // whether year is archived, so its days are left out; nil archives none
	// AlwaysCommit makes a sync commit and push even when nothing changed,
	// with an empty commit when needed.
	AlwaysCommit bool

	cfg   config.LogRepo
	store *store.Store
	state string
	dir   string // the expanded repo path

	written *checkpoint // what the last Write wrote, or nil
}

// New returns a Repo that syncs s with the log repository cfg, keeping its
// checkpoint in the state dir.
func New(cfg config.LogRepo, s *store.Store, state string) *Repo {
	return &Repo{cfg: cfg, store: s, state: state}
}

// Dir returns the log repo's path, with a leading ~ as the home directory.
func Dir(cfg config.LogRepo) (string, error) {
	dir, err := platform.ExpandHome(cfg.Path, platform.SystemEnv().Home)
	if err != nil {
		return "", fmt.Errorf("log_repo.path %w", err)
	}
	return dir, nil
}

// Sync pushes the store's unpushed and changed days through the day of
// through, with the settings.
func (r *Repo) Sync(ctx context.Context, through time.Time) error {
	if err := r.Write(ctx, through); err != nil {
		return err
	}
	return r.Commit(ctx, EventsMessage(through))
}

// File is a file to commit, by its slash-separated path in the log repo.
type File struct {
	Path    string
	Content []byte
}

// GeneratedPath returns where the log repo keeps the lines that the day's
// last report merge generated: events/YYYY/MM/DD.generated.md.
func GeneratedPath(day time.Time) string {
	return path.Join(store.EventsDir, day.Format("2006/01/02")+".generated.md")
}

// Write writes the day of through and the store's unpushed and changed days
// before it, and the settings, into the log repo without committing them.
func (r *Repo) Write(ctx context.Context, through time.Time) error {
	r.written = nil
	started := time.Now()
	cp, err := readCheckpoint(r.state)
	if err != nil {
		return err
	}
	days, err := r.days(ctx, cp, through)
	if err != nil || len(days) == 0 && !r.AlwaysCommit {
		return err
	}
	if err := r.open(ctx); err != nil {
		return err
	}
	for _, day := range days {
		if err := r.writeDay(ctx, day); err != nil {
			return err
		}
	}
	if err := r.writeChanges(); err != nil {
		return err
	}
	if err := r.publishSettings(); err != nil {
		return err
	}
	r.written = &checkpoint{day: through, synced: started}
	return nil
}

// Commit writes files into the log repo and commits them with what Write
// wrote, then pushes. It does nothing when Write wrote nothing.
func (r *Repo) Commit(ctx context.Context, message string, files ...File) error {
	if r.written == nil {
		return nil
	}
	paths := []string{"events", settingsDir}
	for _, f := range files {
		if err := writeFile(r.dir, f.Path, f.Content); err != nil {
			return err
		}
		paths = append(paths, f.Path)
	}
	committed, err := r.commit(ctx, message, paths...)
	if err != nil {
		return err
	}
	if !committed && r.AlwaysCommit {
		if _, err := r.git(ctx, "commit", "-q", "--allow-empty", "-m", message); err != nil {
			return err
		}
	}
	if err := r.push(ctx); err != nil {
		return err
	}
	return r.setCheckpoint(*r.written)
}

// FileTimeSlack widens "changed since" to cover coarse file times and small
// clock steps; a day read again without changes is a no-op.
const FileTimeSlack = 2 * time.Second

// days returns the store days through the day of through that are the day
// of through, on or after the checkpoint day, or whose file changed since the
// last sync, leaving out the archived years.
func (r *Repo) days(ctx context.Context, cp checkpoint, through time.Time) ([]time.Time, error) {
	all, err := r.store.Days(ctx, time.Time{}, through)
	if err != nil {
		return nil, err
	}
	var days []time.Time
	archived := map[int]bool{}
	for _, day := range all {
		y := day.Year()
		if _, ok := archived[y]; !ok {
			archived[y] = r.Archived != nil && r.Archived(y)
		}
		if archived[y] {
			continue
		}
		due, err := r.due(cp, day)
		if err != nil {
			return nil, err
		}
		if due || day.AddDate(0, 0, 1).After(through) {
			days = append(days, day)
		}
	}
	return days, nil
}

// due reports whether the store's day that starts at day is on or after the
// checkpoint day, or its file changed since the last sync.
func (r *Repo) due(cp checkpoint, day time.Time) (bool, error) {
	if day.AddDate(0, 0, 1).After(cp.day) {
		return true, nil
	}
	info, err := os.Stat(r.store.Path(day))
	if err != nil {
		return false, fmt.Errorf("check day file: %w", err)
	}
	return info.ModTime().After(cp.synced.Add(-FileTimeSlack)), nil
}

// checkpointFile is the file in the state dir that holds the checkpoint.
const checkpointFile = "logrepo.checkpoint"

// checkpoint is the last pushed day and when the sync that pushed it started.
type checkpoint struct {
	day, synced time.Time
}

// LastPush returns when the sync that last pushed from the state dir started,
// or the zero time before any push.
func LastPush(state string) (time.Time, error) {
	cp, err := readCheckpoint(state)
	return cp.synced, err
}

// readCheckpoint reads the checkpoint in the state dir, or zero times before
// any push.
func readCheckpoint(state string) (checkpoint, error) {
	b, err := os.ReadFile(filepath.Join(state, checkpointFile))
	if errors.Is(err, fs.ErrNotExist) {
		return checkpoint{}, nil
	}
	if err != nil {
		return checkpoint{}, fmt.Errorf("read checkpoint: %w", err)
	}
	var cp checkpoint
	fields := append(strings.Fields(string(b)), "", "")
	if cp.day, err = time.Parse(time.RFC3339Nano, fields[0]); err != nil {
		return checkpoint{}, fmt.Errorf("read checkpoint: %w", err)
	}
	if fields[1] != "" {
		if cp.synced, err = time.Parse(time.RFC3339Nano, fields[1]); err != nil {
			return checkpoint{}, fmt.Errorf("read checkpoint: %w", err)
		}
	}
	return cp, nil
}

// setCheckpoint records cp.
func (r *Repo) setCheckpoint(cp checkpoint) error {
	if err := os.MkdirAll(r.state, 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	lines := cp.day.Format(time.RFC3339Nano) + "\n" + cp.synced.Format(time.RFC3339Nano) + "\n"
	if err := os.WriteFile(filepath.Join(r.state, checkpointFile), []byte(lines), 0o600); err != nil {
		return fmt.Errorf("write checkpoint: %w", err)
	}
	return nil
}

// settingsDir is the directory of the log repo that holds the settings.
const settingsDir = ".devtrack"

// publishSettings replaces the settings directory with the repo's Settings.
func (r *Repo) publishSettings() error {
	dir := filepath.Join(r.dir, settingsDir)
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove old settings: %w", err)
	}
	for name, b := range r.Settings {
		if err := writeFile(dir, name, b); err != nil {
			return err
		}
	}
	return nil
}

// writeFile writes b to the slash-separated path name under root, creating
// its directories.
func writeFile(root, name string, b []byte) error {
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", name, err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// commit commits the changed files under paths with message, if any changed,
// and reports whether it did.
func (r *Repo) commit(ctx context.Context, message string, paths ...string) (bool, error) {
	status, err := r.git(ctx, append([]string{"status", "--porcelain", "-z", "--untracked-files=all", "--"}, paths...)...)
	if err != nil || status == "" {
		return false, err
	}
	var changed []string
	for _, entry := range strings.Split(strings.TrimSuffix(status, "\x00"), "\x00") {
		changed = append(changed, entry[3:]) // "XY path"
	}
	if _, err := r.git(ctx, append([]string{"add", "-A", "--"}, changed...)...); err != nil {
		return false, err
	}
	_, err = r.git(ctx, "commit", "-q", "-m", message)
	return err == nil, err
}

// pushAttempts is how many times push tries before giving up.
const pushAttempts = 3

// push pushes the current branch, rebasing it on the remote's and trying
// again when the push fails. A rebase that fails is aborted.
func (r *Repo) push(ctx context.Context) error {
	branch, err := r.git(ctx, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return err
	}
	for i := 1; ; i++ {
		_, err := r.git(ctx, "push", "-q", "-u", "origin", branch)
		if err == nil || i == pushAttempts {
			return err
		}
		if err := r.rebase(ctx, branch); err != nil {
			return err
		}
	}
}

// rebase rebases the current branch on the remote's branch, keeping empty
// commits whatever the Git version or rebase backend. A failed rebase is
// aborted.
func (r *Repo) rebase(ctx context.Context, branch string) error {
	if _, err := r.git(ctx, "fetch", "-q", "origin", branch); err != nil {
		return err
	}
	if _, err := r.git(ctx, "rebase", "-q", "--keep-empty", "FETCH_HEAD"); err != nil {
		_, abortErr := r.git(ctx, "rebase", "--abort")
		return errors.Join(err, abortErr)
	}
	return nil
}

// open clones the remote into the repo path unless a clone is there, and
// marks day files merge=union.
func (r *Repo) open(ctx context.Context) error {
	dir, err := Dir(r.cfg)
	if err != nil {
		return err
	}
	r.dir = dir
	if err := r.clone(ctx); err != nil {
		return err
	}
	return r.unionMerge(ctx)
}

// clone clones the remote into the repo path unless a repository is there,
// in which case its origin must be the configured remote.
func (r *Repo) clone(ctx context.Context) error {
	if _, err := os.Stat(filepath.Join(r.dir, ".git")); err == nil {
		origin, err := r.git(ctx, "remote", "get-url", "origin")
		if err != nil {
			return err
		}
		if want := strings.TrimSpace(r.cfg.Remote); strings.TrimSpace(origin) != want {
			return fmt.Errorf("log repo %s has origin %s, not log_repo.remote %s", r.dir, origin, want)
		}
		return nil
	}
	if _, err := gitx.Run(ctx, nil, "clone", "-q", r.cfg.Remote, r.dir); err != nil {
		return err
	}
	// Git may rewrite a local remote's path; keep it as configured.
	_, err := r.git(ctx, "remote", "set-url", "origin", strings.TrimSpace(r.cfg.Remote))
	return err
}

// unionAttr makes Git merge day files by keeping the lines of both sides, so
// a rebase over another machine's lines never conflicts.
const unionAttr = "events/**/*.jsonl merge=union\n"

// unionMerge adds unionAttr to the repo's local attributes unless it is there.
func (r *Repo) unionMerge(ctx context.Context) error {
	path, err := r.git(ctx, "rev-parse", "--git-path", "info/attributes")
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.dir, path)
	}
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read git attributes: %w", err)
	}
	if bytes.Contains(old, []byte(unionAttr)) {
		return nil
	}
	if len(old) > 0 && old[len(old)-1] != '\n' {
		old = append(old, '\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create git info dir: %w", err)
	}
	if err := os.WriteFile(path, append(old, unionAttr...), 0o644); err != nil {
		return fmt.Errorf("write git attributes: %w", err)
	}
	return nil
}

// writeDay appends the store's events of day that the repo's day file lacks,
// matched by id.
func (r *Repo) writeDay(ctx context.Context, day time.Time) error {
	missing, _, err := r.missing(ctx, r.dir, day)
	if err != nil {
		return err
	}
	if err := r.store.Under(r.dir).Append(ctx, missing...); err != nil {
		return err
	}
	return r.writeDiffs(ctx, day)
}

// Holds reports whether the log repo's day file has every event of the
// store's day, matched by id.
func (r *Repo) Holds(ctx context.Context, day time.Time) (bool, error) {
	dir, err := Dir(r.cfg)
	if err != nil {
		return false, err
	}
	missing, have, err := r.missing(ctx, dir, day)
	return have > 0 && len(missing) == 0, err
}

// missing returns the store's events of day that the day file of the log
// repo at dir lacks, matched by id, and how many events that file has.
func (r *Repo) missing(ctx context.Context, dir string, day time.Time) ([]event.Event, int, error) {
	evs, err := r.store.Raw(ctx, day)
	if err != nil {
		return nil, 0, err
	}
	have, err := r.store.Under(dir).Raw(ctx, day)
	if err != nil {
		return nil, 0, err
	}
	seen := make(map[string]bool, len(have))
	for _, e := range have {
		seen[e.ID] = true
	}
	var missing []event.Event
	for _, e := range evs {
		if !seen[e.ID] {
			missing = append(missing, e)
		}
	}
	return missing, len(have), nil
}

// git runs git with args in the repo.
func (r *Repo) git(ctx context.Context, args ...string) (string, error) {
	return gitx.Run(ctx, nil, append([]string{"-C", r.dir}, args...)...)
}

// EventsMessage is the message of a commit of events alone through the day
// of through.
func EventsMessage(through time.Time) string {
	return "chore: events through " + through.Format(time.DateOnly)
}
