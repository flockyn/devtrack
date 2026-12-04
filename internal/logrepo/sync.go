package logrepo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
	days, err := r.store.Days(ctx, time.Time{}, through)
	if err != nil {
		return err
	}
	if err := r.clone(ctx); err != nil {
		return err
	}
	for _, day := range days {
		if err := r.writeDay(ctx, day); err != nil {
			return err
		}
	}
	if _, err := r.git(ctx, "add", "--", "events"); err != nil {
		return err
	}
	if _, err := r.git(ctx, "commit", "-q", "-m", "Add events through "+through.Format(time.DateOnly)); err != nil {
		return err
	}
	_, err = r.git(ctx, "push", "-q", "-u", "origin", "HEAD")
	return err
}

// clone clones the remote into the repo path unless a repository is there.
func (r *Repo) clone(ctx context.Context) error {
	if _, err := os.Stat(filepath.Join(r.cfg.Path, ".git")); err == nil {
		return nil
	}
	_, err := gitx.Run(ctx, nil, "clone", "-q", r.cfg.Remote, r.cfg.Path)
	return err
}

// writeDay writes the store's events of day to its file in the repo.
func (r *Repo) writeDay(ctx context.Context, day time.Time) error {
	evs, err := r.store.Raw(ctx, day)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	for _, e := range evs {
		line, err := json.Marshal(e)
		if err != nil {
			return fmt.Errorf("encode event: %w", err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	path := filepath.Join(r.cfg.Path, "events", filepath.FromSlash(day.Format("2006/01/02"))+".jsonl")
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
