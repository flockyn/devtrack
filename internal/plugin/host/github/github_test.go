package github

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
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
		"ssl_verify": config.TypeBool, "mine": config.TypeBool,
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

// commit returns the API path of the fixture head commit of pull request n.
func commit(n int) string {
	return fmt.Sprintf("%s/commits/0000000000000000000000000000000000abc0%02d", repo, n)
}

func TestChangesReportsPullRequestsByState(t *testing.T) {
	h := serve(t, map[string]string{
		repo + "/pulls?head=team:feature/login":  "pulls_open.json",
		repo + "/pulls?head=team:fix/typo":       "pulls_merged.json",
		repo + "/pulls?head=team:spike/cache":    "pulls_closed.json",
		repo + "/pulls?head=team:feature/export": "pulls_failed.json",
		commit(12) + "/status":                   "status_open.json",
		commit(12) + "/check-runs":               "check_runs_open.json",
		commit(11) + "/status":                   "status_merged.json",
		commit(11) + "/check-runs":               "check_runs_merged.json",
		commit(9) + "/status":                    "status_closed.json",
		commit(9) + "/check-runs":                "check_runs_closed.json",
		commit(13) + "/status":                   "status_failed.json",
		commit(13) + "/check-runs":               "check_runs_failed.json",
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
		{Number: 12, Title: "Add login form", State: "open", URL: web + "12", Pipeline: "pending", Project: "app", Branch: branches[0]},
		{Number: 11, Title: "Fix typo in README", State: "merged", URL: web + "11", Pipeline: "success", Project: "app", Branch: branches[1]},
		{Number: 9, Title: "Try a response cache", State: "closed", URL: web + "9", Project: "app", Branch: branches[3]},
		{Number: 13, Title: "Export reports as CSV", State: "open", URL: web + "13", Pipeline: "failure", Project: "app", Branch: branches[4]},
	}, got)
}

func TestChangesFailsOnAnErrorStatus(t *testing.T) {
	h := serve(t, nil)
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	_, err := h.Changes(context.Background(), day, branches)
	assert.EqualError(t, err, "github: GET /api/v3/repos/team/app/pulls: 404 Not Found")
}

func TestChangesCountsAStatusErrorAsAFailure(t *testing.T) {
	h := hostFor(t, func(w http.ResponseWriter, r *http.Request) {
		switch path := r.URL.Path; {
		case strings.HasSuffix(path, "/pulls"):
			_, _ = w.Write([]byte(`[{"number": 1, "state": "open", "updated_at": "2026-12-03T09:00:00Z", "head": {"sha": "abc"}}]`))
		case strings.HasSuffix(path, "/status"):
			_, _ = w.Write([]byte(`{"state": "error", "total_count": 1}`))
		default:
			_, _ = w.Write([]byte(`{"check_runs": []}`))
		}
	})
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	got, err := h.Changes(context.Background(), day, branches)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "failure", got[0].Pipeline)
}

func TestChangesFollowsPages(t *testing.T) {
	h := serve(t, map[string]string{
		repo + "/pulls?head=team:feature/login":        "pulls_open.json",
		repo + "/pulls?head=team:feature/login&page=2": "pulls_merged.json",
		commit(12) + "/status":                         "status_open.json",
		commit(12) + "/check-runs":                     "check_runs_open.json",
		commit(11) + "/status":                         "status_merged.json",
		commit(11) + "/check-runs":                     "check_runs_merged.json",
	})
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "feature/login"}}

	got, err := h.Changes(context.Background(), day, branches)
	require.NoError(t, err)
	var numbers []int
	for _, c := range got {
		numbers = append(numbers, c.Number)
	}
	assert.Equal(t, []int{12, 11}, numbers)
}

func TestChangesRetriesOnceWhenRateLimited(t *testing.T) {
	for _, code := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		var calls atomic.Int32
		h := hostFor(t, func(w http.ResponseWriter, _ *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(code)
				return
			}
			_, _ = w.Write([]byte("[]"))
		})
		branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

		got, err := h.Changes(context.Background(), day, branches)
		require.NoError(t, err, code)
		assert.Empty(t, got, code)
		assert.Equal(t, int32(2), calls.Load(), code)
	}
}

func TestChangesFailsWhenStillRateLimited(t *testing.T) {
	for name, header := range map[string]http.Header{
		"again":        {"Retry-After": {"0"}},
		"long wait":    {"Retry-After": {"3600"}},
		"quota is out": {"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"1796342400"}},
	} {
		h := hostFor(t, func(w http.ResponseWriter, _ *http.Request) {
			for k, v := range header {
				w.Header()[k] = v
			}
			w.WriteHeader(http.StatusForbidden)
		})
		branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

		_, err := h.Changes(context.Background(), day, branches)
		assert.EqualError(t, err, "github: rate limited; try again later", name)
	}
}

func TestChangesFailsOnAForbiddenStatus(t *testing.T) {
	h := hostFor(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	_, err := h.Changes(context.Background(), day, branches)
	assert.EqualError(t, err, "github: GET /api/v3/repos/team/app/pulls: 403 Forbidden")
}

func TestChangesStopsAtRequestsLastUpdatedBeforeTheDay(t *testing.T) {
	var pages atomic.Int32
	queries := make(chan url.Values, 1)
	h := hostFor(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !strings.HasSuffix(r.URL.Path, "/pulls"):
			_, _ = w.Write([]byte(`{}`))
		case pages.Add(1) == 1:
			queries <- r.URL.Query()
			w.Header().Set("Link", `<http://`+r.Host+r.URL.Path+`?page=2>; rel="next"`)
			_, _ = w.Write([]byte(`[
				{"number": 2, "updated_at": "2026-12-03T09:00:00Z"},
				{"number": 1, "updated_at": "2026-12-02T23:59:59Z"}
			]`))
		default:
			_, _ = w.Write([]byte(`[{"number": 0, "updated_at": "2026-11-30T10:00:00Z"}]`))
		}
	})
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	got, err := h.Changes(context.Background(), day, branches)
	require.NoError(t, err)
	var numbers []int
	for _, c := range got {
		numbers = append(numbers, c.Number)
	}
	assert.Equal(t, []int{2}, numbers)
	assert.Equal(t, int32(1), pages.Load())
	query := <-queries
	assert.Equal(t, "updated", query.Get("sort"))
	assert.Equal(t, "desc", query.Get("direction"))
}

func TestChangesFindsRequestsUpdatedEarlierOnTheDay(t *testing.T) {
	berlin := time.FixedZone("CET", 60*60)
	late := time.Date(2026, time.December, 3, 23, 30, 0, 0, berlin)
	h := hostFor(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/pulls") {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write([]byte(`[
			{"number": 2, "updated_at": "2026-12-03T00:00:00+01:00"},
			{"number": 1, "updated_at": "2026-12-02T23:59:59+01:00"}
		]`))
	})
	branches := []host.Branch{{Remote: h.base.String() + "/team/app.git", Name: "main"}}

	got, err := h.Changes(context.Background(), late, branches)
	require.NoError(t, err)
	var numbers []int
	for _, c := range got {
		numbers = append(numbers, c.Number)
	}
	assert.Equal(t, []int{2}, numbers)
}

func TestChangesChecksTheCertificateUnlessSSLVerifyIsFalse(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	branches := []host.Branch{{Remote: srv.URL + "/team/app.git", Name: "main"}}

	h, err := New(config.Section{"type": "github", "url": srv.URL, "token": "ghp_example"})
	require.NoError(t, err)
	_, err = h.Changes(context.Background(), day, branches)
	assert.ErrorContains(t, err, "certificate")

	h, err = New(config.Section{"type": "github", "url": srv.URL, "token": "ghp_example", "ssl_verify": false})
	require.NoError(t, err)
	_, err = h.Changes(context.Background(), day, branches)
	assert.NoError(t, err)
}

// dayRange is the search range of the test day in UTC.
const dayRange = "2026-12-03T00:00:00Z..2026-12-03T23:59:59Z"

// searches are the pull requests the fake search API finds, by query.
var searches = map[string][]int{
	"is:pr author:@me created:" + dayRange:                 {31},
	"is:pr involves:@me closed:" + dayRange:                {33, 40, 41},
	"is:pr involves:@me merged:" + dayRange:                {32},
	"is:pr reviewed-by:@me updated:>=2026-12-03T00:00:00Z": {32, 34, 35, 36, 37, 40},
}

// mineServer is a fake GitHub for Mine: the user jdoe, the issue search over
// the mine fixtures by searches, each pull request with its reviews and
// issue, and no checks. It records the search queries asked.
func mineServer(t *testing.T) (*Host, func() []string) {
	t.Helper()
	var pulls []map[string]any
	require.NoError(t, json.Unmarshal(fixtures.GitHub(t, "mine_pulls.json"), &pulls))
	var reviews, issues map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(fixtures.GitHub(t, "mine_reviews.json"), &reviews))
	require.NoError(t, json.Unmarshal(fixtures.GitHub(t, "mine_issues.json"), &issues))
	byNumber := map[string]map[string]any{}
	for _, p := range pulls {
		byNumber[fmt.Sprint(p["number"])] = p
	}
	var mu sync.Mutex
	var asked []string
	h := hostFor(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer ghp_example", r.Header.Get("Authorization"))
		path := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v3")
		rest, _ := strings.CutPrefix(path, "/repos/team/app/")
		kind, n, _ := strings.Cut(rest, "/")
		n, sub, _ := strings.Cut(n, "/")
		switch {
		case path == "/user":
			_, _ = w.Write(fixtures.GitHub(t, "user.json"))
		case path == "/search/issues":
			q := r.URL.Query().Get("q")
			mu.Lock()
			asked = append(asked, q)
			mu.Unlock()
			items := []map[string]any{}
			for _, n := range searches[q] {
				p := byNumber[strconv.Itoa(n)]
				items = append(items, map[string]any{
					"number": n, "title": p["title"], "html_url": p["html_url"], "state": p["state"],
					"repository_url": "https://github.example.com/api/v3/repos/team/app", "pull_request": map[string]any{"url": p["url"]},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": len(items), "incomplete_results": false, "items": items})
		case kind == "pulls" && sub == "reviews":
			_, _ = w.Write([]byte(cmp.Or(string(reviews[n]), "[]")))
		case kind == "pulls" && byNumber[n] != nil:
			_ = json.NewEncoder(w).Encode(byNumber[n])
		case kind == "issues" && issues[n] != nil:
			_, _ = w.Write(issues[n])
		case kind == "commits" && strings.HasSuffix(path, "/status"):
			_, _ = w.Write([]byte(`{"state":"pending","total_count":0,"statuses":[]}`))
		case kind == "commits" && strings.HasSuffix(path, "/check-runs"):
			_, _ = w.Write([]byte(`{"total_count":0,"check_runs":[]}`))
		default:
			assert.Fail(t, "unexpected request", r.URL.String())
			http.NotFound(w, r)
		}
	})
	return h, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

func TestMineReportsThePullRequestsTheUserWorkedOnThatDay(t *testing.T) {
	h, _ := mineServer(t)

	got, err := h.Mine(context.Background(), day)

	require.NoError(t, err)
	const web = "https://github.example.com/team/app/pull/"
	remote := "https://github.example.com/team/app.git"
	assert.Equal(t, []host.Change{
		{Number: 31, Title: "Release 2.4", State: "open", URL: web + "31", Project: "app",
			Branch: host.Branch{Remote: remote, Name: "release/2.4"}, Role: host.RoleAuthor},
		{Number: 33, Title: "Response cache", State: "closed", URL: web + "33", Project: "app",
			Branch: host.Branch{Remote: remote, Name: "spike/cache"}, Role: host.RoleCloser},
		{Number: 41, Title: "Legacy export", State: "closed", URL: web + "41", Project: "app",
			Branch: host.Branch{Remote: remote, Name: "spike/legacy-export"}, Role: host.RoleCloser},
		{Number: 32, Title: "Referral rewards", State: "merged", URL: web + "32", Project: "app",
			Branch: host.Branch{Remote: remote, Name: "feature/referral"}, Role: host.RoleMerger},
		{Number: 34, Title: "Partner sign-up", State: "open", URL: web + "34", Project: "app",
			Branch: host.Branch{Remote: remote, Name: "feature/partners"}, Role: host.RoleReviewer},
		{Number: 35, Title: "Rate limit", State: "open", URL: web + "35", Project: "app",
			Branch: host.Branch{Remote: remote, Name: "fix/rate-limit"}, Role: host.RoleReviewer, Approved: true},
		{Number: 40, Title: "Retry budget", State: "closed", URL: web + "40", Project: "app",
			Branch: host.Branch{Remote: remote, Name: "fix/retry-budget"}, Role: host.RoleReviewer, Approved: true},
	}, got)
}

func TestMineSearchesTheDayInItsZone(t *testing.T) {
	h, asked := mineServer(t)
	late := time.Date(2026, time.December, 3, 23, 30, 0, 0, time.FixedZone("CET", 60*60))

	_, err := h.Mine(context.Background(), late)

	require.NoError(t, err)
	r := "2026-12-03T00:00:00+01:00..2026-12-03T23:59:59+01:00"
	assert.Equal(t, []string{
		"is:pr author:@me created:" + r, "is:pr involves:@me closed:" + r, "is:pr involves:@me merged:" + r,
		"is:pr reviewed-by:@me updated:>=2026-12-03T00:00:00+01:00",
	}, asked())
}
