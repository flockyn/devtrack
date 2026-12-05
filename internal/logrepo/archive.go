package logrepo

import (
	"context"
	"time"
)

// Pull clones the log repo when it is missing, then rebases it on the
// remote's branch, if the remote has it yet.
func (r *Repo) Pull(ctx context.Context) error {
	dir, err := Dir(r.cfg)
	if err != nil {
		return err
	}
	r.dir = dir
	if err := r.clone(ctx); err != nil {
		return err
	}
	if err := r.unionMerge(ctx); err != nil {
		return err
	}
	branch, err := r.git(ctx, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return err
	}
	heads, err := r.git(ctx, "ls-remote", "--heads", "origin", branch)
	if err != nil || heads == "" {
		return err
	}
	_, err = r.git(ctx, "pull", "-q", "--rebase", "origin", branch)
	return err
}

// Publish commits the changes under the slash-separated paths, removals
// included, with message and pushes. It needs a Pull first.
func (r *Repo) Publish(ctx context.Context, message string, paths ...string) error {
	if err := r.commit(ctx, message, paths...); err != nil {
		return err
	}
	return r.push(ctx)
}

// Pushed reports whether the store's day that starts at day was pushed: it
// is before the checkpoint day and its file has not changed since that sync.
func (r *Repo) Pushed(day time.Time) (bool, error) {
	cp, err := readCheckpoint(r.state)
	if err != nil {
		return false, err
	}
	due, err := r.due(cp, day)
	return !due, err
}
