package logrepo

import (
	"context"
	"slices"
	"time"

	"github.com/flockyn/devtrack/internal/diffs"
)

// writeDiffs appends the store's records of day that the repo's diffs file
// lacks, matched by repo and SHA, without why their mode applied.
func (r *Repo) writeDiffs(ctx context.Context, day time.Time) error {
	local, err := r.store.Diffs(ctx, day)
	if err != nil || len(local) == 0 {
		return err
	}
	repo := r.store.Under(r.dir)
	have, err := repo.Diffs(ctx, day)
	if err != nil {
		return err
	}
	var missing []diffs.Record
	for _, d := range local {
		if !slices.ContainsFunc(have, func(h diffs.Record) bool { return h.Repo == d.Repo && h.SHA == d.SHA }) {
			missing = append(missing, d.Pushed())
		}
	}
	return repo.AppendDiffs(ctx, day, missing...)
}
