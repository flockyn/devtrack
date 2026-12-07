package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/host"
)

// timeout bounds each request; maxWait is the longest Retry-After waited out.
const (
	timeout = 30 * time.Second
	maxWait = time.Minute
)

var errRateLimited = errors.New("rate limited; try again later")

// init registers the plugin under the built-in github spec, so config
// validation stays the same.
func init() {
	spec, ok := config.Lookup(config.KindHost, "github")
	if !ok {
		panic("github: no built-in config spec")
	}
	plugin.Register(config.KindHost, "github", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// Host looks up pull requests on github.com or one GitHub Enterprise Server.
type Host struct {
	base   *url.URL
	api    string // base URL of the REST API
	token  string
	client *http.Client
}

// New makes a Host from a valid [[hosts]] section, for github.com when it
// has no url.
func New(s config.Section) (*Host, error) {
	raw, api := "https://github.com", "https://api.github.com"
	if u := s.String("url"); u != "" {
		raw, api = u, strings.TrimSuffix(u, "/")+"/api/v3"
	}
	base, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("github url: %w", err)
	}
	token, err := s.Secret("token").Resolve()
	if err != nil {
		return nil, fmt.Errorf("github token: %w", err)
	}
	return &Host{base: base, api: api, token: token, client: host.Client(s, timeout)}, nil
}

// Changes returns the pull requests of the branches pushed to this GitHub.
func (h *Host) Changes(ctx context.Context, day time.Time, branches []host.Branch) ([]host.Change, error) {
	since := host.DayOf(day).Start
	var out []host.Change
	for _, b := range branches {
		repo, ok := repoPath(h.base, b.Remote)
		if !ok {
			continue
		}
		owner, _, _ := strings.Cut(repo, "/")
		query := url.Values{
			"head": {owner + ":" + b.Name}, "state": {"all"}, "sort": {"updated"}, "direction": {"desc"}, "per_page": {"100"},
		}
		pulls, err := h.pulls(ctx, h.api+"/repos/"+repo+"/pulls?"+query.Encode(), since)
		if err != nil {
			return nil, err
		}
		for _, pr := range pulls {
			checks, err := h.checks(ctx, repo, pr.Head.SHA)
			if err != nil {
				return nil, err
			}
			out = append(out, host.Change{
				Number: pr.Number, Title: pr.Title, State: pr.state(), URL: pr.HTMLURL, Pipeline: checks, Project: pr.Base.Repo.Name, Branch: b,
			})
		}
	}
	return out, nil
}

// Mine returns the pull requests the token's user opened, merged, closed,
// reviewed or approved on day: those the search API finds for them on the
// day, kept when one of these happened within it.
func (h *Host) Mine(ctx context.Context, day time.Time) ([]host.Change, error) {
	w := host.DayOf(day)
	var me user
	if _, err := h.get(ctx, h.api+"/user", &me); err != nil {
		return nil, err
	}
	l := mine{h: h, me: me.Login, w: w}
	within := w.Start.Format(time.RFC3339) + ".." + w.End.Add(-time.Second).Format(time.RFC3339)
	reviews := "is:pr reviewed-by:@me updated:" + within
	var out []host.Change
	dropped := map[string]bool{} // fetched with no role, outside the review search
	for _, q := range []string{
		"is:pr author:@me created:" + within, "is:pr involves:@me closed:" + within, "is:pr involves:@me merged:" + within, reviews,
	} {
		found, err := l.search(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, it := range found {
			if (dropped[it.HTMLURL] && q != reviews) || slices.ContainsFunc(out, func(c host.Change) bool { return c.URL == it.HTMLURL }) {
				continue
			}
			c, err := l.change(ctx, it, q == reviews)
			if err != nil {
				return nil, err
			}
			if c.Role != "" {
				out = append(out, c)
			} else {
				dropped[it.HTMLURL] = true
			}
		}
	}
	return out, nil
}

// user is a GitHub user, as far as the plugin reads one.
type user struct {
	Login string `json:"login"`
}

// mine looks up what the user me did on one GitHub within a day.
type mine struct {
	h  *Host
	me string // login
	w  host.Day
}

// is reports whether u is the user.
func (l mine) is(u *user) bool {
	return u != nil && strings.EqualFold(u.Login, l.me)
}

// searchItem holds the fields read from an issue search result.
type searchItem struct {
	Number        int    `json:"number"`
	HTMLURL       string `json:"html_url"`
	RepositoryURL string `json:"repository_url"`
}

// search returns the issues and pull requests the search query q finds.
func (l mine) search(ctx context.Context, q string) ([]searchItem, error) {
	var all []searchItem
	next := l.h.api + "/search/issues?" + url.Values{"q": {q}, "per_page": {"100"}}.Encode()
	for next != "" {
		var page struct {
			Items []searchItem `json:"items"`
		}
		n, err := l.h.get(ctx, next, &page)
		if err != nil {
			return nil, err
		}
		all, next = append(all, page.Items...), n
	}
	return all, nil
}

// change returns the pull request it as a change with the most significant
// role the user had on it within the day; with no role when they had none.
// The reviews of a request they reviewed or merged tell an approval.
func (l mine) change(ctx context.Context, it searchItem, reviewing bool) (host.Change, error) {
	_, repo, _ := strings.Cut(it.RepositoryURL, "/repos/")
	pulls := l.h.api + "/repos/" + repo + "/pulls/" + strconv.Itoa(it.Number)
	var pr pullRequest
	if _, err := l.h.get(ctx, pulls, &pr); err != nil {
		return host.Change{}, err
	}
	var c host.Change
	var closed, reviewed bool
	var err error
	if pr.MergedAt == nil && l.w.Holds(pr.ClosedAt) {
		if closed, err = l.closedBy(ctx, pulls); err != nil {
			return c, err
		}
	}
	switch {
	case l.is(&pr.User) && l.w.Holds(&pr.CreatedAt):
		c.Role = host.RoleAuthor
	case l.w.Holds(pr.MergedAt) && l.is(pr.MergedBy):
		c.Role = host.RoleMerger
		_, c.Approved, err = l.review(ctx, pulls)
	case closed:
		c.Role = host.RoleCloser
	case reviewing:
		if reviewed, c.Approved, err = l.review(ctx, pulls); reviewed {
			c.Role = host.RoleReviewer
		}
	}
	if err != nil || c.Role == "" {
		return host.Change{}, err
	}
	if c.Pipeline, err = l.h.checks(ctx, repo, pr.Head.SHA); err != nil {
		return host.Change{}, err
	}
	c.Number, c.Title, c.State, c.URL, c.Project = pr.Number, pr.Title, pr.state(), pr.HTMLURL, pr.Base.Repo.Name
	c.Branch = host.Branch{Remote: pr.Base.Repo.HTMLURL + ".git", Name: pr.Head.Ref}
	return c, nil
}

// closedBy reports whether the user closed the pull request at the API URL
// pull, as its issue tells.
func (l mine) closedBy(ctx context.Context, pull string) (bool, error) {
	var issue struct {
		ClosedBy *user `json:"closed_by"`
	}
	i := strings.LastIndex(pull, "/pulls/")
	_, err := l.h.get(ctx, pull[:i]+"/issues/"+pull[i+len("/pulls/"):], &issue)
	return l.is(issue.ClosedBy), err
}

// review reports whether the user submitted a review of the pull request at
// the API URL pull within the day, and whether one approved it.
func (l mine) review(ctx context.Context, pull string) (reviewed, approved bool, err error) {
	for next := pull + "/reviews?per_page=100"; next != ""; {
		var reviews []struct {
			User        user       `json:"user"`
			State       string     `json:"state"`
			SubmittedAt *time.Time `json:"submitted_at"`
		}
		if next, err = l.h.get(ctx, next, &reviews); err != nil {
			return false, false, err
		}
		for _, r := range reviews {
			if l.is(&r.User) && l.w.Holds(r.SubmittedAt) {
				reviewed, approved = true, approved || r.State == "APPROVED"
			}
		}
	}
	return reviewed, approved, nil
}

// pullRequest holds the fields read from a GitHub pull request.
type pullRequest struct {
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	State     string     `json:"state"`
	HTMLURL   string     `json:"html_url"`
	User      user       `json:"user"`
	CreatedAt time.Time  `json:"created_at"`
	ClosedAt  *time.Time `json:"closed_at"`
	MergedAt  *time.Time `json:"merged_at"`
	MergedBy  *user      `json:"merged_by"`
	UpdatedAt time.Time  `json:"updated_at"`
	Head      struct {
		SHA string `json:"sha"`
		Ref string `json:"ref"`
	} `json:"head"`
	Base struct {
		Repo struct {
			Name    string `json:"name"`
			HTMLURL string `json:"html_url"`
		} `json:"repo"`
	} `json:"base"`
}

// state is open, closed, or merged when the pull request was merged.
func (pr pullRequest) state() string {
	if pr.MergedAt != nil {
		return "merged"
	}
	return pr.State
}

// failedRun holds the check run conclusions that count as a failure.
var failedRun = map[string]bool{
	"failure": true, "timed_out": true, "cancelled": true, "action_required": true, "startup_failure": true,
}

// checks combines the commit statuses and check runs of sha into failure,
// pending or success, the first that any of them has; empty when it has none.
func (h *Host) checks(ctx context.Context, repo, sha string) (string, error) {
	commit := h.api + "/repos/" + repo + "/commits/" + sha
	var status struct {
		State      string `json:"state"`
		TotalCount int    `json:"total_count"`
	}
	if _, err := h.get(ctx, commit+"/status", &status); err != nil {
		return "", err
	}
	var runs struct {
		CheckRuns []struct {
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	if _, err := h.get(ctx, commit+"/check-runs?per_page=100", &runs); err != nil {
		return "", err
	}
	failed := status.TotalCount > 0 && (status.State == "failure" || status.State == "error")
	pending := status.TotalCount > 0 && status.State == "pending"
	passed := status.TotalCount > 0 && status.State == "success"
	for _, r := range runs.CheckRuns {
		switch {
		case r.Status != "completed":
			pending = true
		case failedRun[r.Conclusion]:
			failed = true
		default:
			passed = true
		}
	}
	switch {
	case failed:
		return "failure", nil
	case pending:
		return "pending", nil
	case passed:
		return "success", nil
	}
	return "", nil
}

// pulls returns the pull requests listed at rawURL, most recently updated
// first, page by page until one was last updated before since.
func (h *Host) pulls(ctx context.Context, rawURL string, since time.Time) ([]pullRequest, error) {
	var all []pullRequest
	for next := rawURL; next != ""; {
		var items []pullRequest
		n, err := h.get(ctx, next, &items)
		if err != nil {
			return nil, err
		}
		next = n
		for _, pr := range items {
			if pr.UpdatedAt.Before(since) {
				return all, nil
			}
			all = append(all, pr)
		}
	}
	return all, nil
}

// get decodes the JSON response to the API request at rawURL into v, and
// returns the URL of the next page, empty on the last page.
func (h *Host) get(ctx context.Context, rawURL string, v any) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+h.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := h.do(req)
	if err != nil {
		return "", fmt.Errorf("github: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github: GET %s: %s", req.URL.Path, resp.Status)
	}
	return nextLink(resp.Header.Get("Link")), json.NewDecoder(resp.Body).Decode(v)
}

// nextLink returns the rel="next" URL of a Link header, or empty.
func nextLink(header string) string {
	for _, link := range strings.Split(header, ",") {
		target, params, _ := strings.Cut(link, ";")
		if strings.Contains(params, `rel="next"`) {
			return strings.Trim(strings.TrimSpace(target), "<>")
		}
	}
	return ""
}

// do sends req, and once more after the Retry-After wait of a rate limited
// response when that wait is at most maxWait.
func (h *Host) do(req *http.Request) (*http.Response, error) {
	for retried := false; ; retried = true {
		resp, err := h.client.Do(req)
		if err != nil || !rateLimited(resp) {
			return resp, err
		}
		_ = resp.Body.Close()
		if retried {
			return nil, errRateLimited
		}
		secs, err := strconv.Atoi(resp.Header.Get("Retry-After"))
		wait := time.Duration(secs) * time.Second
		if err != nil || wait > maxWait {
			return nil, errRateLimited
		}
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(wait):
		}
	}
}

// rateLimited reports whether resp is a 429, or a 403 that has a Retry-After
// or no requests remaining.
func rateLimited(resp *http.Response) bool {
	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		return true
	case http.StatusForbidden:
		return resp.Header.Get("Retry-After") != "" || resp.Header.Get("X-RateLimit-Remaining") == "0"
	}
	return false
}
