package collector

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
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
	if !h.Recorded() {
		return nil, nil
	}
	repo, ok := c.Scope.Repo(dir)
	if !ok {
		return nil, nil
	}
	var evs []event.Event
	var err error
	switch h.Name {
	case "post-commit":
		evs, err = c.commit(ctx, dir)
	case "post-checkout":
		evs, err = c.action(ctx, dir, event.Event{Type: event.Checkout})
	case "post-merge":
		evs, err = c.action(ctx, dir, event.Event{Type: event.Merge})
	case "post-rewrite":
		evs, err = c.action(ctx, dir, event.Event{Type: event.Rewrite, Text: h.Args[0]})
	case "pre-push":
		evs, err = c.push(ctx, dir, h)
	}
	if err != nil || len(evs) == 0 {
		return nil, err
	}
	remote := evs[0].Remote
	if remote == "" {
		if remote, err = readRemote(ctx, dir); err != nil {
			return nil, err
		}
	}
	for i, e := range evs {
		e.Repo, e.Remote = repo, remote
		e.Subject, e.Branch, e.Ref = c.Redact.Redact(e.Subject), c.Redact.Redact(e.Branch), c.Redact.Redact(e.Ref)
		evs[i] = e.Sealed()
	}
	return evs, nil
}

// push returns a push of each ref Git is about to send, deletions left out,
// when the user is tracked.
func (c Capturer) push(ctx context.Context, dir string, h Hook) ([]event.Event, error) {
	refs, err := pushedRefs(h.Stdin)
	if err != nil || len(refs) == 0 {
		return nil, err
	}
	user, err := c.user(ctx, dir)
	if err != nil || user == "" {
		return nil, err
	}
	at, remote := c.now(), stripCredentials(h.Args[1])
	evs := make([]event.Event, len(refs))
	for i, r := range refs {
		evs[i] = event.Event{
			Type: event.Push, Time: at, Author: user, Remote: remote,
			Branch: branchName(r.local), Ref: r.remote, SHA: r.sha,
		}
	}
	return evs, nil
}

// branchName returns the branch ref names, or "" when it is not a branch.
func branchName(ref string) string {
	if b, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
		return b
	}
	return ""
}

// pushedRef is one line of pre-push input.
type pushedRef struct{ local, sha, remote string }

// pushedRefs reads the refs pre-push gets on standard input, skipping deletions.
func pushedRefs(r io.Reader) ([]pushedRef, error) {
	var refs []pushedRef
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 4 && strings.Trim(f[1], "0") != "" {
			refs = append(refs, pushedRef{local: f[0], sha: f[1], remote: f[2]})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read pushed refs: %w", err)
	}
	return refs, nil
}

// Recorded reports whether h is a hook run worth recording, judged by its
// name and arguments alone.
func (h Hook) Recorded() bool {
	switch h.Name {
	case "post-commit", "post-merge":
		return true
	case "post-rewrite":
		return len(h.Args) > 0
	case "pre-push":
		return len(h.Args) == 2 && h.Stdin != nil
	case "post-checkout":
		return len(h.Args) == 3 && h.Args[2] == "1" && strings.Trim(h.Args[0], "0") != ""
	}
	return false
}

// commit returns the commit HEAD points to when its author is tracked and no
// rebase is in progress.
func (c Capturer) commit(ctx context.Context, dir string) ([]event.Event, error) {
	head, err := readHead(ctx, dir)
	if err != nil || !c.Scope.Identity(head.author) {
		return nil, err
	}
	if skip, err := rebasing(ctx, dir, head); skip || err != nil {
		return nil, err
	}
	return []event.Event{{
		Type: event.Commit, Time: head.time.In(c.Loc), Branch: head.branch,
		SHA: head.sha, Subject: head.subject, Author: head.author,
	}}, nil
}

// action returns e completed with HEAD and done now by the user, when the
// user is tracked. A checkout leaves out the commit's subject and is skipped
// while a rebase is in progress.
func (c Capturer) action(ctx context.Context, dir string, e event.Event) ([]event.Event, error) {
	user, err := c.user(ctx, dir)
	if err != nil || user == "" {
		return nil, err
	}
	head, err := readHead(ctx, dir)
	if err != nil {
		return nil, err
	}
	if e.Type == event.Checkout {
		if skip, err := rebasing(ctx, dir, head); skip || err != nil {
			return nil, err
		}
	}
	e.Time, e.Author, e.Branch, e.SHA = c.now(), user, head.branch, head.sha
	if e.Type != event.Checkout {
		e.Subject = head.subject
	}
	return []event.Event{e}, nil
}

// user returns the email Git records as the author in dir, or "" when it is
// not a tracked identity.
func (c Capturer) user(ctx context.Context, dir string) (string, error) {
	out, err := gitx.Run(ctx, nil, "-C", dir, "var", "GIT_AUTHOR_IDENT")
	if err != nil {
		return "", err
	}
	_, rest, _ := strings.Cut(out, "<")
	email, _, _ := strings.Cut(rest, ">")
	if !c.Scope.Identity(email) {
		return "", nil
	}
	return email, nil
}

// now returns the current time to the second in the capturer's zone.
func (c Capturer) now() time.Time {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	return now().In(c.Loc).Truncate(time.Second)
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

// rebasing reports whether a rebase is in progress in dir at head: HEAD is
// detached and Git keeps a rebase folder, or HEAD's last move was a rebase's
// first checkout, made before the apply backend writes its folder.
func rebasing(ctx context.Context, dir string, head commit) (bool, error) {
	if head.branch != "" {
		return false, nil
	}
	out, err := gitx.Run(ctx, nil, "-C", dir, "rev-parse",
		"--git-path", "rebase-merge", "--git-path", "rebase-apply", "--git-path", "logs/HEAD")
	if err != nil {
		return false, err
	}
	paths := strings.Split(out, "\n")
	if len(paths) != 3 {
		return false, fmt.Errorf("read rebase state: unexpected output %q", out)
	}
	for i, p := range paths {
		if p = strings.TrimSuffix(p, "\r"); !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		paths[i] = p
	}
	for _, p := range paths[:2] {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return true, nil
		}
	}
	return strings.Contains(lastLine(paths[2]), " (start): checkout "), nil
}

// lastLine returns the last line of the file at path, read from its last
// 4 KiB, or "" when it cannot be read.
func lastLine(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return ""
	}
	buf := make([]byte, min(fi.Size(), 4096))
	if _, err := f.ReadAt(buf, fi.Size()-int64(len(buf))); err != nil {
		return ""
	}
	text := strings.TrimRight(string(buf), "\r\n")
	return text[strings.LastIndexByte(text, '\n')+1:]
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
