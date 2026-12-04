package logrepo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/gitx"
	"github.com/flockyn/devtrack/internal/store"
)

// Repo syncs a store's events with a log repository.
type Repo struct {
	cfg   config.LogRepo
	store *store.Store
	state string
}

// New returns a Repo that syncs s with the log repository cfg, keeping its
// checkpoint in the state dir.
func New(cfg config.LogRepo, s *store.Store, state string) *Repo {
	return &Repo{cfg: cfg, store: s, state: state}
}

// Sync pushes the store's unpushed days through the day of through.
func (r *Repo) Sync(ctx context.Context, through time.Time) error {
	from, err := r.checkpoint()
	if err != nil {
		return err
	}
	days, err := r.store.Days(ctx, from, through)
	if err != nil || len(days) == 0 {
		return err
	}
	if err := r.clone(ctx); err != nil {
		return err
	}
	if err := r.unionMerge(ctx); err != nil {
		return err
	}
	for _, day := range days {
		if err := r.writeDay(ctx, day); err != nil {
			return err
		}
	}
	if err := r.commit(ctx, "Add events through "+through.Format(time.DateOnly)); err != nil {
		return err
	}
	if err := r.push(ctx); err != nil {
		return err
	}
	return r.setCheckpoint(through)
}

// checkpointFile is the file in the state dir that holds the last pushed day.
const checkpointFile = "logrepo.checkpoint"

// checkpoint returns the last pushed day, or the zero time before any push.
func (r *Repo) checkpoint() (time.Time, error) {
	b, err := os.ReadFile(filepath.Join(r.state, checkpointFile))
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("read checkpoint: %w", err)
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	if err != nil {
		return time.Time{}, fmt.Errorf("read checkpoint: %w", err)
	}
	return t, nil
}

// setCheckpoint records t as the last pushed day.
func (r *Repo) setCheckpoint(t time.Time) error {
	if err := os.MkdirAll(r.state, 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	line := t.Format(time.RFC3339) + "\n"
	if err := os.WriteFile(filepath.Join(r.state, checkpointFile), []byte(line), 0o600); err != nil {
		return fmt.Errorf("write checkpoint: %w", err)
	}
	return nil
}

// commit commits the changed day files with message, if any changed.
func (r *Repo) commit(ctx context.Context, message string) error {
	changed, err := r.git(ctx, "status", "--porcelain", "--", "events")
	if err != nil || changed == "" {
		return err
	}
	if _, err := r.git(ctx, "add", "--", "events"); err != nil {
		return err
	}
	_, err = r.git(ctx, "commit", "-q", "-m", message)
	return err
}

// pushAttempts is how many times push tries before giving up.
const pushAttempts = 3

// push pushes the current branch, rebasing it on the remote's and trying
// again when the push fails.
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
		if _, err := r.git(ctx, "pull", "-q", "--rebase", "origin", branch); err != nil {
			return err
		}
	}
}

// clone clones the remote into the repo path unless a repository is there.
func (r *Repo) clone(ctx context.Context) error {
	if _, err := os.Stat(filepath.Join(r.cfg.Path, ".git")); err == nil {
		return nil
	}
	_, err := gitx.Run(ctx, nil, "clone", "-q", r.cfg.Remote, r.cfg.Path)
	return err
}

// unionAttr makes Git merge day files by keeping the lines of both sides, so
// a rebase over another machine's lines never conflicts.
const unionAttr = "*.jsonl merge=union\n"

// unionMerge adds unionAttr to the repo's local attributes unless it is there.
func (r *Repo) unionMerge(ctx context.Context) error {
	path, err := r.git(ctx, "rev-parse", "--git-path", "info/attributes")
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.cfg.Path, path)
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

// writeDay appends the store's events of day that its file in the repo lacks,
// matched by id, keeping the lines already there.
func (r *Repo) writeDay(ctx context.Context, day time.Time) error {
	evs, err := r.store.Raw(ctx, day)
	if err != nil {
		return err
	}
	path := filepath.Join(r.cfg.Path, "events", filepath.FromSlash(day.Format("2006/01/02"))+".jsonl")
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read day file: %w", err)
	}
	have, err := store.Decode(bytes.NewReader(old))
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(have))
	for _, e := range have {
		seen[e.ID] = true
	}
	buf := bytes.NewBuffer(old)
	if len(old) > 0 && old[len(old)-1] != '\n' {
		buf.WriteByte('\n')
	}
	for _, e := range evs {
		if seen[e.ID] {
			continue
		}
		line, err := json.Marshal(e)
		if err != nil {
			return fmt.Errorf("encode event: %w", err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create day dir: %w", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write day file: %w", err)
	}
	return nil
}

// git runs git with args in the repo.
func (r *Repo) git(ctx context.Context, args ...string) (string, error) {
	return gitx.Run(ctx, nil, append([]string{"-C", r.cfg.Path}, args...)...)
}
