package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/test/fixtures"
)

var day = time.Date(2026, time.December, 3, 0, 0, 0, 0, time.UTC)

func TestBuildMakesAGitHubHost(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_GITHUB_TOKEN", "ghp_example")
	s := config.Section{"type": "github", "token": "env:DEVTRACK_TEST_GITHUB_TOKEN"}

	h, err := plugin.Build[host.Host](config.KindHost, s)
	require.NoError(t, err)
	gh, ok := h.(*Host)
	require.True(t, ok)
	assert.Equal(t, "github.com", gh.base.Hostname())
	assert.Equal(t, "https://api.github.com", gh.api)
	assert.Equal(t, "ghp_example", gh.token)
	assert.Positive(t, gh.client.Timeout)
}

func TestBuildMakesAGitHubEnterpriseHost(t *testing.T) {
	s := config.Section{"type": "github", "url": "https://github.example.com/", "token": "ghp_example"}

	h, err := plugin.Build[host.Host](config.KindHost, s)
	require.NoError(t, err)
	gh, ok := h.(*Host)
	require.True(t, ok)
	assert.Equal(t, "github.example.com", gh.base.Hostname())
	assert.Equal(t, "https://github.example.com/api/v3", gh.api)
}

func TestBuildFailsWithoutTheToken(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_GITHUB_TOKEN", "")
	s := config.Section{"type": "github", "token": "env:DEVTRACK_TEST_GITHUB_TOKEN"}

	_, err := plugin.Build[host.Host](config.KindHost, s)
	assert.EqualError(t, err, "github token: environment variable DEVTRACK_TEST_GITHUB_TOKEN is not set")
}

func TestSpecIsTheBuiltinOne(t *testing.T) {
	spec, ok := config.Lookup(config.KindHost, "github")
	require.True(t, ok)
	assert.Equal(t, map[string]config.ValueType{
		"url": config.TypeURL, "token": config.TypeSecret, "requires_vpn": config.TypeBool,
	}, spec.Keys)
	assert.Equal(t, []string{"token"}, spec.Required)
}

const repo = "/api/v3/repos/team/app"

// serve answers each request whose path, with ?head= and &page= past the
// first when it has them, is in routes with that GitHub fixture, and any
// other with 404. It sets a next Link when routes holds the next page.
func serve(t *testing.T, routes map[string]string) *Host {
	t.Helper()
	return hostFor(t, func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.EscapedPath()
		if head := r.URL.Query().Get("head"); head != "" {
			key += "?head=" + head
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		page = max(page, 1)
		if _, ok := routes[key+"&page="+strconv.Itoa(page+1)]; ok {
			next := *r.URL
			q := next.Query()
			q.Set("page", strconv.Itoa(page+1))
			next.RawQuery = q.Encode()
			w.Header().Set("Link", `<http://`+r.Host+next.String()+`>; rel="next", <http://`+r.Host+`/last>; rel="last"`)
		}
		if page > 1 {
			key += "&page=" + strconv.Itoa(page)
		}
		name, ok := routes[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		assert.Equal(t, "Bearer ghp_example", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixtures.GitHub(t, name))
	})
}

// hostFor returns a Host for a test server that answers with handler.
func hostFor(t *testing.T, handler http.HandlerFunc) *Host {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	h, err := New(config.Section{"type": "github", "url": srv.URL, "token": "ghp_example"})
	require.NoError(t, err)
	return h
}

func TestChangesReportsPullRequestsByState(t *testing.T) {
	h := serve(t, map[string]string{
		repo + "/pulls?head=team:feature/login":  "pulls_open.json",
		repo + "/pulls?head=team:fix/typo":       "pulls_merged.json",
		repo + "/pulls?head=team:spike/cache":    "pulls_closed.json",
		repo + "/pulls?head=team:feature/export": "pulls_failed.json",
	})
	https := h.base.String() + "/team/app.git"
	ssh := "git@" + h.base.Hostname() + ":team/app.git"
	branches := []host.Branch{
		{Remote: https, Name: "feature/login"},
		{Remote: ssh, Name: "fix/typo"},
		{Remote: "git@gitlab.example.com:team/app.git", Name: "elsewhere"},
		{Remote: https, Name: "spike/cache"},
		{Remote: https, Name: "feature/export"},
	}

	got, err := h.Changes(context.Background(), day, branches)
	require.NoError(t, err)
	const web = "https://github.example.com/team/app/pull/"
	assert.Equal(t, []host.Change{
		{Number: 12, Title: "Add login form", State: "open", URL: web + "12"},
		{Number: 11, Title: "Fix typo in README", State: "merged", URL: web + "11"},
		{Number: 9, Title: "Try a response cache", State: "closed", URL: web + "9"},
		{Number: 13, Title: "Export reports as CSV", State: "open", URL: web + "13"},
	}, got)
}

func TestChangesFailsOnAnErrorStatus(t *testing.T) {
	h := serve(t, nil)
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	_, err := h.Changes(context.Background(), day, branches)
	assert.EqualError(t, err, "github: GET /api/v3/repos/team/app/pulls: 404 Not Found")
}
