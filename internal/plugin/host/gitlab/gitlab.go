package gitlab

import (
	"context"
	"encoding/json"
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

const timeout = 30 * time.Second

// init registers the plugin under the built-in gitlab spec, so config
// validation stays the same.
func init() {
	spec, _ := config.Lookup(config.KindHost, "gitlab")
	plugin.Register(config.KindHost, "gitlab", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// Host looks up merge requests on one GitLab.
type Host struct {
	base   *url.URL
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
	return &Host{base: base, token: token, client: &http.Client{Timeout: timeout}}, nil
}

// Changes returns the merge requests of the branches pushed to this GitLab.
func (h *Host) Changes(ctx context.Context, day time.Time, branches []host.Branch) ([]host.Change, error) {
	var out []host.Change
	for _, b := range branches {
		project, ok := projectPath(h.base, b.Remote)
		if !ok {
			continue
		}
		changes, err := h.branchChanges(ctx, project, b.Name)
		if err != nil {
			return nil, err
		}
		out = append(out, changes...)
	}
	return out, nil
}

type mergeRequest struct {
	IID          int    `json:"iid"`
	Title        string `json:"title"`
	State        string `json:"state"`
	WebURL       string `json:"web_url"`
	HeadPipeline *struct {
		Status string `json:"status"`
	} `json:"head_pipeline"`
}

// branchChanges returns the merge requests from branch in project, each with
// its latest pipeline status.
func (h *Host) branchChanges(ctx context.Context, project, branch string) ([]host.Change, error) {
	path := "/projects/" + url.PathEscape(project) + "/merge_requests"
	var list []mergeRequest
	if err := h.get(ctx, path+"?"+url.Values{"source_branch": {branch}}.Encode(), &list); err != nil {
		return nil, err
	}
	changes := make([]host.Change, 0, len(list))
	for _, item := range list {
		var mr mergeRequest
		if err := h.get(ctx, path+"/"+strconv.Itoa(item.IID), &mr); err != nil {
			return nil, err
		}
		c := host.Change{Number: mr.IID, Title: mr.Title, State: mr.State, URL: mr.WebURL}
		if mr.HeadPipeline != nil {
			c.Pipeline = mr.HeadPipeline.Status
		}
		changes = append(changes, c)
	}
	return changes, nil
}

// get decodes the JSON response to the API request at path into v.
func (h *Host) get(ctx context.Context, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(h.base.String(), "/")+"/api/v4"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("PRIVATE-TOKEN", h.token)
	resp, err := h.client.Do(req)
	if err != nil {
		return fmt.Errorf("gitlab: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("gitlab: GET %s: %s", req.URL.Path, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}
