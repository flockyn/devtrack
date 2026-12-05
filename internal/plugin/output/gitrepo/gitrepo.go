package gitrepo

import (
	"context"
	"time"

	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/plugin/output"
)

// Output commits the report to the log repo.
type Output struct {
	repo *logrepo.Repo
}

// New returns the output that commits to repo.
func New(repo *logrepo.Repo) *Output {
	return &Output{repo: repo}
}

// Publish commits the report and its generated lines with what the repo's
// Write wrote, and pushes.
// Without a report it commits the events alone.
func (o *Output) Publish(ctx context.Context, r output.Report) error {
	if r.Path == "" {
		return o.repo.Commit(ctx, logrepo.EventsMessage(r.Day))
	}
	return o.repo.Commit(ctx, "docs: "+r.Day.Format(time.DateOnly),
		logrepo.File{Path: r.Path, Content: r.Content},
		logrepo.File{Path: logrepo.GeneratedPath(r.Day), Content: r.Generated})
}
