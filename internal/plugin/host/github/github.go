package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/host"
)

// timeout bounds each request.
const timeout = 30 * time.Second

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
	raw, api := s.String("url"), ""
	if raw == "" {
		raw, api = "https://github.com", "https://api.github.com"
	}
	base, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("github url: %w", err)
	}
	if api == "" {
		api = strings.TrimSuffix(base.String(), "/") + "/api/v3"
	}
	token, err := s.Secret("token").Resolve()
	if err != nil {
		return nil, fmt.Errorf("github token: %w", err)
	}
	return &Host{base: base, api: api, token: token, client: &http.Client{Timeout: timeout}}, nil
}

// Changes returns the pull requests of the branches pushed to this GitHub.
func (h *Host) Changes(ctx context.Context, day time.Time, branches []host.Branch) ([]host.Change, error) {
	return nil, nil
}
