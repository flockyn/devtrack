package gitlab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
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

func TestBuildMakesAGitLabHost(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_GITLAB_TOKEN", "glpat-example")
	s := config.Section{"type": "gitlab", "url": "https://gitlab.example.com", "token": "env:DEVTRACK_TEST_GITLAB_TOKEN"}

	h, err := plugin.Build[host.Host](config.KindHost, s)
	require.NoError(t, err)
	gl, ok := h.(*Host)
	require.True(t, ok)
	assert.Equal(t, "https://gitlab.example.com", gl.base.String())
	assert.Equal(t, "glpat-example", gl.token)
	assert.Positive(t, gl.client.Timeout)
}

func TestBuildFailsWithoutTheToken(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_GITLAB_TOKEN", "")
	s := config.Section{"type": "gitlab", "url": "https://gitlab.example.com", "token": "env:DEVTRACK_TEST_GITLAB_TOKEN"}

	_, err := plugin.Build[host.Host](config.KindHost, s)
	assert.EqualError(t, err, "gitlab token: environment variable DEVTRACK_TEST_GITLAB_TOKEN is not set")
}

func TestSpecIsTheBuiltinOne(t *testing.T) {
	spec, ok := config.Lookup(config.KindHost, "gitlab")
	require.True(t, ok)
	assert.Equal(t, map[string]config.ValueType{
		"url": config.TypeURL, "token": config.TypeSecret, "requires_vpn": config.TypeBool,
		"ssl_verify": config.TypeBool,
	}, spec.Keys)
	assert.Equal(t, []string{"url", "token"}, spec.Required)
}

const project = "/api/v4/projects/group%2Fsub%2Fapp/merge_requests"

// projectInfo is the project the merge requests of project belong to.
const projectInfo = "/api/v4/projects/group%2Fsub%2Fapp"

// serve answers each request whose path, with ?source_branch= and &page=
// past the first when it has them, is in routes with that GitLab fixture, and
// any other with 404. It sets X-Next-Page when routes holds the next page.
func serve(t *testing.T, routes map[string]string) *Host {
	t.Helper()
	return hostFor(t, func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.EscapedPath()
		if b := r.URL.Query().Get("source_branch"); b != "" {
			key += "?source_branch=" + b
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		page = max(page, 1)
		if _, ok := routes[key+"&page="+strconv.Itoa(page+1)]; ok {
			w.Header().Set("X-Next-Page", strconv.Itoa(page+1))
		}
		if page > 1 {
			key += "&page=" + strconv.Itoa(page)
		}
		name, ok := routes[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		assert.Equal(t, "glpat-example", r.Header.Get("PRIVATE-TOKEN"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixtures.GitLab(t, name))
	})
}

// hostFor returns a Host for a test server that answers with handler.
func hostFor(t *testing.T, handler http.HandlerFunc) *Host {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	h, err := New(config.Section{"type": "gitlab", "url": srv.URL, "token": "glpat-example"})
	require.NoError(t, err)
	return h
}

func TestChangesReportsMergeRequestsByState(t *testing.T) {
	h := serve(t, map[string]string{
		project + "?source_branch=feature/login":  "merge_requests_open.json",
		project + "/12":                           "merge_request_open.json",
		project + "?source_branch=fix/typo":       "merge_requests_merged.json",
		project + "/11":                           "merge_request_merged.json",
		project + "?source_branch=spike/cache":    "merge_requests_closed.json",
		project + "/9":                            "merge_request_closed.json",
		project + "?source_branch=feature/export": "merge_requests_failed.json",
		project + "/13":                           "merge_request_failed.json",
		projectInfo:                               "project.json",
	})
	https := h.base.String() + "/group/sub/app.git"
	ssh := "git@" + h.base.Hostname() + ":group/sub/app.git"
	branches := []host.Branch{
		{Remote: https, Name: "feature/login"},
		{Remote: ssh, Name: "fix/typo"},
		{Remote: "git@github.example.com:group/sub/app.git", Name: "elsewhere"},
		{Remote: https, Name: "spike/cache"},
		{Remote: https, Name: "feature/export"},
	}

	got, err := h.Changes(context.Background(), day, branches)
	require.NoError(t, err)
	const web = "https://gitlab.example.com/group/sub/app/-/merge_requests/"
	assert.Equal(t, []host.Change{
		{Number: 12, Title: "Add login form", State: "opened", URL: web + "12", Pipeline: "running", Project: "Sign-in App", Branch: branches[0]},
		{Number: 11, Title: "Fix typo in README", State: "merged", URL: web + "11", Pipeline: "success", Project: "Sign-in App", Branch: branches[1]},
		{Number: 9, Title: "Try a response cache", State: "closed", URL: web + "9", Project: "Sign-in App", Branch: branches[3]},
		{Number: 13, Title: "Export reports as CSV", State: "opened", URL: web + "13", Pipeline: "failed", Project: "Sign-in App", Branch: branches[4]},
	}, got)
}

func TestChangesKeepsTheRequestsWithoutANameWhenTheProjectCannotBeRead(t *testing.T) {
	h := serve(t, map[string]string{
		project + "?source_branch=fix/typo": "merge_requests_merged.json",
		project + "/11":                     "merge_request_merged.json",
	})
	branches := []host.Branch{{Remote: h.base.String() + "/group/sub/app.git", Name: "fix/typo"}}

	got, err := h.Changes(context.Background(), day, branches)

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 11, Title: "Fix typo in README", State: "merged",
		URL: "https://gitlab.example.com/group/sub/app/-/merge_requests/11", Pipeline: "success", Branch: branches[0]}}, got)
}

func TestChangesFollowsPages(t *testing.T) {
	h := serve(t, map[string]string{
		project + "?source_branch=feature/login":        "merge_requests_open.json",
		project + "?source_branch=feature/login&page=2": "merge_requests_merged.json",
		project + "/12": "merge_request_open.json",
		project + "/11": "merge_request_merged.json",
		projectInfo:     "project.json",
	})
	branches := []host.Branch{{Remote: h.base.String() + "/group/sub/app.git", Name: "feature/login"}}

	got, err := h.Changes(context.Background(), day, branches)
	require.NoError(t, err)
	var numbers []int
	for _, c := range got {
		numbers = append(numbers, c.Number)
	}
	assert.Equal(t, []int{12, 11}, numbers)
}

func TestChangesRetriesOnceWhenRateLimited(t *testing.T) {
	var calls atomic.Int32
	h := hostFor(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte("[]"))
	})
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	got, err := h.Changes(context.Background(), day, branches)
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Equal(t, int32(2), calls.Load())
}

func TestChangesFailsWhenStillRateLimited(t *testing.T) {
	h := hostFor(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	_, err := h.Changes(context.Background(), day, branches)
	assert.EqualError(t, err, "gitlab: rate limited; try again later")
}

func TestChangesFailsOnAnErrorStatus(t *testing.T) {
	h := serve(t, nil)
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	_, err := h.Changes(context.Background(), day, branches)
	assert.EqualError(t, err, "gitlab: GET /api/v4/projects/team/app/merge_requests: 404 Not Found")
}

func TestChangesAsksForRequestsUpdatedSinceTheDay(t *testing.T) {
	queries := make(chan url.Values, 1)
	h := hostFor(t, func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.Query()
		_, _ = w.Write([]byte("[]"))
	})
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	_, err := h.Changes(context.Background(), day, branches)
	require.NoError(t, err)
	assert.Equal(t, "2026-12-03T00:00:00Z", (<-queries).Get("updated_after"))
}

func TestChangesAsksForRequestsUpdatedSinceTheStartOfTheDay(t *testing.T) {
	queries := make(chan url.Values, 1)
	h := hostFor(t, func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.Query()
		_, _ = w.Write([]byte("[]"))
	})
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}
	late := time.Date(2026, time.December, 3, 23, 30, 0, 0, time.FixedZone("CET", 60*60))

	_, err := h.Changes(context.Background(), late, branches)
	require.NoError(t, err)
	assert.Equal(t, "2026-12-03T00:00:00+01:00", (<-queries).Get("updated_after"))
}

func TestChangesChecksTheCertificateUnlessSSLVerifyIsFalse(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	branches := []host.Branch{{Remote: srv.URL + "/group/sub/app.git", Name: "main"}}

	h, err := New(config.Section{"type": "gitlab", "url": srv.URL, "token": "glpat-example"})
	require.NoError(t, err)
	_, err = h.Changes(context.Background(), day, branches)
	assert.ErrorContains(t, err, "certificate")

	h, err = New(config.Section{"type": "gitlab", "url": srv.URL, "token": "glpat-example", "ssl_verify": false})
	require.NoError(t, err)
	_, err = h.Changes(context.Background(), day, branches)
	assert.NoError(t, err)
}
