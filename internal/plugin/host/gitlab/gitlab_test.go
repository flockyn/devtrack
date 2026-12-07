package gitlab

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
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
		"ssl_verify": config.TypeBool, "mine": config.TypeBool,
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

// mineServer is a fake GitLab for Mine: the user jdoe (id 7), the merge
// requests of the mine fixtures filtered as GitLab filters them, each one,
// its notes and its project. It records the requests asked for.
func mineServer(t *testing.T) (*Host, func() []string) {
	t.Helper()
	var all []map[string]any
	require.NoError(t, json.Unmarshal(fixtures.GitLab(t, "mine_merge_requests.json"), &all))
	var notes map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(fixtures.GitLab(t, "mine_notes.json"), &notes))
	var mu sync.Mutex
	var asked []string
	h := hostFor(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		assert.Equal(t, "glpat-example", r.Header.Get("PRIVATE-TOKEN"))
		path := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4")
		mr, _, _ := strings.Cut(strings.TrimPrefix(path, "/projects/42/merge_requests/"), "/")
		switch {
		case path == "/user":
			_, _ = w.Write(fixtures.GitLab(t, "user.json"))
		case path == "/merge_requests":
			_ = json.NewEncoder(w).Encode(filterMergeRequests(t, all, r.URL.Query()))
		case path == "/projects/42":
			_, _ = w.Write(fixtures.GitLab(t, "project.json"))
		case strings.HasSuffix(path, "/notes"):
			_, _ = w.Write([]byte(cmp.Or(string(notes[mr]), "[]")))
		case strings.HasPrefix(path, "/projects/42/merge_requests/"):
			i := slices.IndexFunc(all, func(m map[string]any) bool { return fmt.Sprint(m["iid"]) == mr })
			if !assert.GreaterOrEqual(t, i, 0, path) {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(all[i])
		default:
			http.NotFound(w, r)
		}
	})
	return h, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

// filterMergeRequests returns the merge requests of all that match query as
// the list API does, without their head pipeline.
func filterMergeRequests(t *testing.T, all []map[string]any, query url.Values) []map[string]any {
	t.Helper()
	assert.Equal(t, "all", query.Get("scope"))
	after, err := time.Parse(time.RFC3339, query.Get("updated_after"))
	require.NoError(t, err)
	id := func(v any) string {
		u, _ := v.(map[string]any)
		return fmt.Sprint(u["id"])
	}
	out := []map[string]any{}
	for _, m := range all {
		updated, err := time.Parse(time.RFC3339, m["updated_at"].(string))
		require.NoError(t, err)
		reviewers, _ := m["reviewers"].([]any)
		match := !updated.Before(after)
		if query.Has("updated_before") {
			before, err := time.Parse(time.RFC3339, query.Get("updated_before"))
			require.NoError(t, err)
			match = match && updated.Before(before)
		}
		switch {
		case query.Has("author_id"):
			match = match && id(m["author"]) == query.Get("author_id")
		case query.Has("reviewer_id"):
			match = match && slices.ContainsFunc(reviewers, func(r any) bool { return id(r) == query.Get("reviewer_id") })
		case query.Has("merge_user_id"):
			match = match && id(m["merge_user"]) == query.Get("merge_user_id")
		default:
			match = false
		}
		if match {
			out = append(out, maps.Clone(m))
			delete(out[len(out)-1], "head_pipeline")
		}
	}
	return out
}

func TestMineReportsTheRequestsTheUserWorkedOnThatDay(t *testing.T) {
	h, _ := mineServer(t)

	got, err := h.Mine(context.Background(), day)

	require.NoError(t, err)
	const web = "https://gitlab.example.com/group/sub/app/-/merge_requests/"
	remote := "https://gitlab.example.com/group/sub/app.git"
	assert.Equal(t, []host.Change{
		{Number: 21, Title: "Release 2.4", State: "opened", URL: web + "21", Pipeline: "running", Project: "Sign-in App",
			Branch: host.Branch{Remote: remote, Name: "release/2.4"}, Role: host.RoleAuthor},
		{Number: 22, Title: "Referral rewards", State: "merged", URL: web + "22", Pipeline: "success", Project: "Sign-in App",
			Branch: host.Branch{Remote: remote, Name: "feature/referral"}, Role: host.RoleMerger, Approved: true},
		{Number: 23, Title: "Response cache", State: "closed", URL: web + "23", Project: "Sign-in App",
			Branch: host.Branch{Remote: remote, Name: "spike/cache"}, Role: host.RoleCloser},
		{Number: 24, Title: "Partner sign-up", State: "opened", URL: web + "24", Pipeline: "failed", Project: "Sign-in App",
			Branch: host.Branch{Remote: remote, Name: "feature/partners"}, Role: host.RoleReviewer},
		{Number: 25, Title: "Rate limit", State: "opened", URL: web + "25", Pipeline: "success", Project: "Sign-in App",
			Branch: host.Branch{Remote: remote, Name: "fix/rate-limit"}, Role: host.RoleReviewer, Approved: true},
		{Number: 29, Title: "Payout limits", State: "opened", URL: web + "29", Pipeline: "success", Project: "Sign-in App",
			Branch: host.Branch{Remote: remote, Name: "fix/payout-limits"}, Role: host.RoleReviewer},
	}, got)
}

func TestMineAsksForRequestsUpdatedWithinTheDay(t *testing.T) {
	h, asked := mineServer(t)
	late := time.Date(2026, time.December, 3, 23, 30, 0, 0, time.FixedZone("CET", 60*60))

	_, err := h.Mine(context.Background(), late)

	require.NoError(t, err)
	var lists []string
	for _, p := range asked() {
		if strings.HasPrefix(p, "/api/v4/merge_requests?") {
			lists = append(lists, p)
		}
	}
	within := "&updated_after=" + url.QueryEscape("2026-12-03T00:00:00+01:00") +
		"&updated_before=" + url.QueryEscape("2026-12-04T00:00:00+01:00")
	assert.ElementsMatch(t, []string{
		"/api/v4/merge_requests?author_id=7&page=1&per_page=100&scope=all" + within,
		"/api/v4/merge_requests?merge_user_id=7&page=1&per_page=100&scope=all" + within,
		"/api/v4/merge_requests?page=1&per_page=100&reviewer_id=7&scope=all" + within,
	}, lists)
}

func TestMineForAPastDayReadsNoRequestUpdatedAfterIt(t *testing.T) {
	h, asked := mineServer(t)

	got, err := h.Mine(context.Background(), day.AddDate(0, 0, -2))

	require.NoError(t, err)
	assert.Empty(t, got)
	for _, p := range asked() {
		assert.False(t, strings.HasPrefix(p, "/api/v4/projects/"), "read %s", p)
	}
}
