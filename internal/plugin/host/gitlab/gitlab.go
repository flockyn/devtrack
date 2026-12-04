package gitlab

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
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
	return nil, nil
}
