package logrepo

import "context"

// Pull clones the log repo when it is missing, then rebases it on the
// remote's branch.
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
