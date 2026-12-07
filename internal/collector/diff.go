package collector

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
)

// Diff returns the record of the changes of the commit that evs, the events
// Capture returned, record: a commit, or the rewrite of an amend. It returns
// nil for other events and when the repository's diff mode is off.
func (c Capturer) Diff(ctx context.Context, dir string, evs []event.Event) (*diffs.Record, error) {
	if len(evs) == 0 {
		return nil, nil
	}
	e := evs[0]
	if e.Type != event.Commit && (e.Type != event.Rewrite || e.Text != "amend") {
		return nil, nil
	}
	mode, why := c.Scope.DiffMode(c.Diffs, dir, e.Remote)
	dc := diffs.Capturer{Mode: mode, MaxLines: c.Diffs.MaxLines, Exclude: c.Diffs.Exclude, Strict: c.Diffs.Strict}
	r, err := dc.Capture(ctx, dir, e.SHA)
	if r == nil || err != nil {
		return nil, err
	}
	r.Repo = e.Repo
	if r.Why != "" {
		why += "; " + r.Why
	}
	r.Why = why
	c.redactDiff(r)
	return r, nil
}

// redactDiff masks the redaction patterns in r's body, paths and lines.
func (c Capturer) redactDiff(r *diffs.Record) {
	r.Body = c.Redact.Redact(r.Body)
	for i := range r.Files {
		f := &r.Files[i]
		f.Path = c.Redact.Redact(f.Path)
		for j, h := range f.Hunks {
			if strings.HasPrefix(h, "+") || strings.HasPrefix(h, "-") {
				f.Hunks[j] = h[:1] + c.Redact.Redact(h[1:])
			} else {
				f.Hunks[j] = c.Redact.Redact(h)
			}
		}
	}
}

// DiffMode returns the diff mode of the repository at dir whose origin is
// remote, and why: the override of the longest folder pattern matching dir,
// else the first override of remote's host, else diffs.mode.
func (s Scope) DiffMode(d config.Diffs, dir, remote string) (mode, why string) {
	mode, why = d.Mode, "diffs.mode"
	norm := s.norm(dir)
	longest := 0
	for _, o := range d.Override {
		if o.Path != "" && len(o.Path) > longest && matchParents(s.normGlob(o.Path), norm) {
			mode, why, longest = o.Mode, fmt.Sprintf("diffs.override path %q", o.Path), len(o.Path)
		}
	}
	if longest > 0 {
		return mode, why
	}
	host := remoteHost(remote)
	for _, o := range d.Override {
		if o.Host != "" && host != "" && strings.EqualFold(hostOnly(o.Host), host) {
			return o.Mode, fmt.Sprintf("diffs.override host %q", o.Host)
		}
	}
	return mode, why
}

// remoteHost returns the host name of a remote URL or scp-like address,
// such as git@host:org/app.git, or "".
func remoteHost(remote string) string {
	if remote == "" {
		return ""
	}
	if !strings.Contains(remote, "://") {
		_, rest, ok := strings.Cut(remote, "@")
		if !ok {
			rest = remote
		}
		host, _, _ := strings.Cut(rest, ":")
		return host
	}
	u, err := url.Parse(remote)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// hostOnly drops a port from host.
func hostOnly(host string) string {
	h, _, _ := strings.Cut(host, ":")
	return h
}
