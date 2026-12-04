package collector

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/gitx"
)

// Hook is one run of a Git hook: its name, arguments and standard input.
type Hook struct {
	Name  string
	Args  []string
	Stdin io.Reader
}

// Capturer turns hook runs into events for the repositories and identities in Scope.
type Capturer struct {
	Scope  Scope
	Redact *Redactor
	Loc    *time.Location   // zone of the recorded times
	Now    func() time.Time // time of events that have no commit time
}

// Capture returns the events hook h records in the repository at dir, or none
// when the hook, the repository or the identity is not tracked.
func (c Capturer) Capture(ctx context.Context, dir string, h Hook) ([]event.Event, error) {
	if h.Name != "post-commit" {
		return nil, nil
	}
	repo, ok := c.Scope.Repo(dir)
	if !ok {
		return nil, nil
	}
	head, err := readHead(ctx, dir)
	if err != nil || !c.Scope.Identity(head.author) {
		return nil, err
	}
	remote, err := readRemote(ctx, dir)
	if err != nil {
		return nil, err
	}
	return []event.Event{event.Event{
		Type: event.Commit, Time: head.time.In(c.Loc), Repo: repo, Remote: remote,
		Branch: head.branch, SHA: head.sha, Subject: head.subject, Author: head.author,
	}.Sealed()}, nil
}

// commit is what is recorded of the commit HEAD points to.
type commit struct {
	sha, author, branch, subject string
	time                         time.Time
}

// readHead reads HEAD's commit and branch in dir with one git call.
func readHead(ctx context.Context, dir string) (commit, error) {
	out, err := gitx.Run(ctx, nil, "-C", dir, "log", "-1", "--no-show-signature",
		"--decorate=full", "--decorate-refs=HEAD", "--decorate-refs=refs/heads/", "--format=%H%x00%ae%x00%cI%x00%D%x00%s")
	if err != nil {
		return commit{}, err
	}
	f := strings.SplitN(out, "\x00", 5)
	if len(f) != 5 {
		return commit{}, fmt.Errorf("read HEAD: unexpected output %q", out)
	}
	at, err := time.Parse(time.RFC3339, f[2])
	if err != nil {
		return commit{}, fmt.Errorf("read HEAD: %w", err)
	}
	return commit{sha: f[0], author: f[1], time: at, branch: headBranch(f[3]), subject: f[4]}, nil
}

// headBranch returns the branch HEAD points to in a ref decoration, or "" when
// HEAD is detached.
func headBranch(decoration string) string {
	for d := range strings.SplitSeq(decoration, ", ") {
		if b, ok := strings.CutPrefix(d, "HEAD -> refs/heads/"); ok {
			return b
		}
	}
	return ""
}

// stripCredentials returns remote without a password, and without any user
// for HTTP, where tokens are passed as the user.
func stripCredentials(remote string) string {
	if !strings.Contains(remote, "://") {
		return remote
	}
	u, err := url.Parse(remote)
	if err != nil {
		return ""
	}
	switch {
	case u.User == nil:
	case u.Scheme == "http" || u.Scheme == "https":
		u.User = nil
	default:
		u.User = url.User(u.User.Username())
	}
	return u.String()
}

// readRemote returns the URL of the remote origin in dir, or "" when it has none.
func readRemote(ctx context.Context, dir string) (string, error) {
	out, err := gitx.Run(ctx, nil, "-C", dir, "config", "--default", "", "--get", "remote.origin.url")
	if err != nil {
		return "", err
	}
	return stripCredentials(out), nil
}
