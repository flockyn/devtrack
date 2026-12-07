package gitlab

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

// init registers the plugin under the built-in gitlab spec, so config
// validation stays the same.
func init() {
	spec, ok := config.Lookup(config.KindHost, "gitlab")
	if !ok {
		panic("gitlab: no built-in config spec")
	}
	plugin.Register(config.KindHost, "gitlab", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// Host looks up merge requests on one GitLab.
type Host struct {
	base   *url.URL
	api    string // base URL of the REST API
	token  string
	client *http.Client
}

// New makes a Host from a valid [[hosts]] section.
func New(s config.Section) (*Host, error) {
	base, err := url.Parse(s.String("url"))
	if err != nil {
		return nil, fmt.Errorf("gitlab url: %w", err)
	}
	token, err := s.Secret("token").Resolve()
	if err != nil {
		return nil, fmt.Errorf("gitlab token: %w", err)
	}
	api := strings.TrimSuffix(base.String(), "/") + "/api/v4"
	return &Host{base: base, api: api, token: token, client: host.Client(s, timeout)}, nil
}

// Changes returns the merge requests of the branches pushed to this GitLab.
func (h *Host) Changes(ctx context.Context, day time.Time, branches []host.Branch) ([]host.Change, error) {
	since := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	var out []host.Change
	names := map[string]string{} // project path -> name
	for _, b := range branches {
		project, ok := projectPath(h.base, b.Remote)
		if !ok {
			continue
		}
		query := url.Values{"source_branch": {b.Name}, "updated_after": {since.Format(time.RFC3339)}, "per_page": {"100"}}
		changes, err := h.branchChanges(ctx, project, query)
		if err != nil {
			return nil, err
		}
		if _, ok := names[project]; !ok && len(changes) > 0 {
			names[project] = h.projectName(ctx, project)
		}
		for _, c := range changes {
			c.Branch, c.Project = b, names[project]
			out = append(out, c)
		}
	}
	return out, nil
}

// Mine returns the merge requests the token's user opened, merged, closed,
// reviewed or approved on day: those they wrote, merged or review, updated
// since the day, kept when one of these happened within it.
func (h *Host) Mine(ctx context.Context, day time.Time) ([]host.Change, error) {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	l := mine{h: h, w: window{start, start.AddDate(0, 0, 1)}}
	var me user
	if _, err := h.get(ctx, "/user", &me); err != nil {
		return nil, err
	}
	l.me = me.ID
	var out []host.Change
	names := map[int]string{} // project id -> name
	for _, by := range []string{"author_id", "merge_user_id", "reviewer_id"} {
		query := url.Values{"scope": {"all"}, by: {strconv.Itoa(me.ID)}, "updated_after": {start.Format(time.RFC3339)}, "per_page": {"100"}}
		mrs, err := list[mergeRequest](ctx, h, listing{"/merge_requests", query})
		if err != nil {
			return nil, err
		}
		for _, mr := range mrs {
			if slices.ContainsFunc(out, func(c host.Change) bool { return c.URL == mr.WebURL }) {
				continue
			}
			c, err := l.change(ctx, mr, by == "reviewer_id")
			if err != nil {
				return nil, err
			}
			if c.Role == "" {
				continue
			}
			if _, ok := names[mr.ProjectID]; !ok {
				names[mr.ProjectID] = h.projectName(ctx, strconv.Itoa(mr.ProjectID))
			}
			c.Project = names[mr.ProjectID]
			out = append(out, c)
		}
	}
	return out, nil
}

// window is a day from its start, up to its end.
type window struct{ start, end time.Time }

// holds reports whether t is set and within the window.
func (w window) holds(t *time.Time) bool {
	return t != nil && !t.Before(w.start) && t.Before(w.end)
}

// mine looks up what the user me did on one GitLab within a day.
type mine struct {
	h  *Host
	me int // user id
	w  window
}

// change returns mr as a change with the most significant role the user had
// on it within the day, read again for its head pipeline; with no role when
// they had none. The notes of a request they review tell a review or an approval.
func (l mine) change(ctx context.Context, mr mergeRequest, reviewing bool) (host.Change, error) {
	var c host.Change
	switch {
	case mr.Author.ID == l.me && l.w.holds(&mr.CreatedAt):
		c.Role = host.RoleAuthor
	case l.w.holds(mr.MergedAt) && (mr.MergeUser.ID == l.me || mr.MergedBy.ID == l.me):
		c.Role = host.RoleMerger
	case l.w.holds(mr.ClosedAt) && mr.ClosedBy.ID == l.me:
		c.Role = host.RoleCloser
	case reviewing:
		reviewed, approved, err := l.review(ctx, mr)
		if err != nil || !reviewed {
			return c, err
		}
		c.Role, c.Approved = host.RoleReviewer, approved
	default:
		return c, nil
	}
	path := "/projects/" + strconv.Itoa(mr.ProjectID) + "/merge_requests/" + strconv.Itoa(mr.IID)
	var full mergeRequest
	if _, err := l.h.get(ctx, path, &full); err != nil {
		return host.Change{}, err
	}
	project, _, _ := strings.Cut(full.WebURL, "/-/merge_requests/")
	c.Number, c.Title, c.State, c.URL, c.Pipeline = full.IID, full.Title, full.State, full.WebURL, full.HeadPipeline.Status
	c.Branch = host.Branch{Remote: project + ".git", Name: full.SourceBranch}
	return c, nil
}

// approvedNote is the body of the system note GitLab adds on an approval.
const approvedNote = "approved this merge request"

// review reports whether the user left a note or an approval on mr within
// the day, and whether it was an approval.
func (l mine) review(ctx context.Context, mr mergeRequest) (reviewed, approved bool, err error) {
	path := "/projects/" + strconv.Itoa(mr.ProjectID) + "/merge_requests/" + strconv.Itoa(mr.IID) + "/notes"
	notes, err := list[note](ctx, l.h, listing{path, url.Values{"per_page": {"100"}}})
	for _, n := range notes {
		if n.Author.ID != l.me || !l.w.holds(&n.CreatedAt) {
			continue
		}
		approved = approved || (n.System && n.Body == approvedNote)
		reviewed = reviewed || !n.System || n.Body == approvedNote
	}
	return reviewed, approved, err
}

// user is a GitLab user, as far as the plugin reads one.
type user struct {
	ID int `json:"id"`
}

// note holds the fields read from a merge request note.
type note struct {
	Body      string    `json:"body"`
	System    bool      `json:"system"`
	Author    user      `json:"author"`
	CreatedAt time.Time `json:"created_at"`
}

// projectName returns the name of the project at path, or "" when it
// cannot be read: the name is only for display.
func (h *Host) projectName(ctx context.Context, project string) string {
	var p struct {
		Name string `json:"name"`
	}
	if _, err := h.get(ctx, "/projects/"+url.PathEscape(project), &p); err != nil {
		return ""
	}
	return p.Name
}

// mergeRequest holds the fields read from a GitLab merge request.
type mergeRequest struct {
	IID          int        `json:"iid"`
	ProjectID    int        `json:"project_id"`
	Title        string     `json:"title"`
	State        string     `json:"state"`
	WebURL       string     `json:"web_url"`
	SourceBranch string     `json:"source_branch"`
	CreatedAt    time.Time  `json:"created_at"`
	MergedAt     *time.Time `json:"merged_at"`
	ClosedAt     *time.Time `json:"closed_at"`
	Author       user       `json:"author"`
	MergeUser    user       `json:"merge_user"`
	MergedBy     user       `json:"merged_by"` // the older name of merge_user
	ClosedBy     user       `json:"closed_by"`
	HeadPipeline struct {
		Status string `json:"status"`
	} `json:"head_pipeline"`
}

// branchChanges returns the merge requests in project that match query, each
// with its latest pipeline status.
func (h *Host) branchChanges(ctx context.Context, project string, query url.Values) ([]host.Change, error) {
	path := "/projects/" + url.PathEscape(project) + "/merge_requests"
	mrs, err := list[mergeRequest](ctx, h, listing{path, query})
	if err != nil {
		return nil, err
	}
	changes := make([]host.Change, 0, len(mrs))
	for _, item := range mrs {
		var mr mergeRequest
		if _, err := h.get(ctx, path+"/"+strconv.Itoa(item.IID), &mr); err != nil {
			return nil, err
		}
		changes = append(changes, host.Change{
			Number: mr.IID, Title: mr.Title, State: mr.State, URL: mr.WebURL, Pipeline: mr.HeadPipeline.Status,
		})
	}
	return changes, nil
}

// listing is an API path and the query of a list request.
type listing struct {
	path  string
	query url.Values
}

// list returns the items of l, page by page.
func list[T any](ctx context.Context, h *Host, l listing) ([]T, error) {
	var all []T
	for page := "1"; page != ""; {
		l.query.Set("page", page)
		var items []T
		next, err := h.get(ctx, l.path+"?"+l.query.Encode(), &items)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		page = next
	}
	return all, nil
}

// get decodes the JSON response to the API request at path into v, and
// returns the next page number, empty on the last page.
func (h *Host) get(ctx context.Context, path string, v any) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.api+path, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("PRIVATE-TOKEN", h.token)
	resp, err := h.do(req)
	if err != nil {
		return "", fmt.Errorf("gitlab: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gitlab: GET %s: %s", req.URL.Path, resp.Status)
	}
	return resp.Header.Get("X-Next-Page"), json.NewDecoder(resp.Body).Decode(v)
}

// do sends req, and once more after the Retry-After wait of a 429 response
// when that wait is at most maxWait.
func (h *Host) do(req *http.Request) (*http.Response, error) {
	for retried := false; ; retried = true {
		resp, err := h.client.Do(req)
		if err != nil || resp.StatusCode != http.StatusTooManyRequests {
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
