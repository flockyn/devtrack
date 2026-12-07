package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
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
	IID          int    `json:"iid"`
	Title        string `json:"title"`
	State        string `json:"state"`
	WebURL       string `json:"web_url"`
	HeadPipeline struct {
		Status string `json:"status"`
	} `json:"head_pipeline"`
}

// branchChanges returns the merge requests in project that match query, each
// with its latest pipeline status.
func (h *Host) branchChanges(ctx context.Context, project string, query url.Values) ([]host.Change, error) {
	path := "/projects/" + url.PathEscape(project) + "/merge_requests"
	list, err := h.list(ctx, path, query)
	if err != nil {
		return nil, err
	}
	changes := make([]host.Change, 0, len(list))
	for _, item := range list {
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

// list returns the merge requests at path that match query, page by page.
func (h *Host) list(ctx context.Context, path string, query url.Values) ([]mergeRequest, error) {
	var all []mergeRequest
	for page := "1"; page != ""; {
		query.Set("page", page)
		var items []mergeRequest
		next, err := h.get(ctx, path+"?"+query.Encode(), &items)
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
