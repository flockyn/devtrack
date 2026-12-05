package logrepo

import (
	"context"
	"time"
)

// Pull clones the log repo when it is missing, then rebases it on the
// remote's branch, if the remote has it yet.
func (r *Repo) Pull(ctx context.Context) error {
	if err := r.open(ctx); err != nil {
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

// Pushed returns the store days, by their start, that were pushed: before
// the checkpoint day and unchanged since that sync.
func (r *Repo) Pushed(days []time.Time) ([]time.Time, error) {
	cp, err := readCheckpoint(r.state)
	if err != nil {
		return nil, err
	}
	var pushed []time.Time
	for _, day := range days {
		due, err := r.due(cp, day)
		if err != nil {
			return nil, err
		}
		if !due {
			pushed = append(pushed, day)
		}
	}
	return pushed, nil
}
