package fixtures

import (
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// GitLabHost is a fake GitLab that hosts Git repositories over HTTP, pushes
// included, and answers the merge request API with the merged merge request
// fixtures of gitlab/ for every project and branch, and the project API with
// the project fixture.
type GitLabHost struct {
	URL  string
	root string
}

// NewGitLabHost starts a fake GitLab, closed when t ends. It serves Git through
// git http-backend, so git must be on PATH.
func NewGitLabHost(t *testing.T) *GitLabHost {
	t.Helper()
	list, merged := GitLab(t, "merge_requests_merged.json"), GitLab(t, "merge_request_merged.json")
	project := GitLab(t, "project.json")
	git, err := exec.LookPath("git")
	require.NoError(t, err)
	f := &GitLabHost{root: t.TempDir()}
	backend := &cgi.Handler{
		Path:       git,
		Args:       []string{"http-backend"},
		Env:        []string{"GIT_PROJECT_ROOT=" + f.root, "GIT_HTTP_EXPORT_ALL=1"},
		InheritEnv: []string{"HOME", "USERPROFILE", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "TEMP", "TMP"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api, ok := strings.CutPrefix(r.URL.EscapedPath(), "/api/v4/projects/")
		if !ok {
			backend.ServeHTTP(w, r)
			return
		}
		_, mr, found := strings.Cut(api, "/merge_requests")
		switch {
		case !found:
			_, _ = w.Write(project)
		case mr == "":
			_, _ = w.Write(list)
		case mr == "/11":
			_, _ = w.Write(merged)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	f.URL = srv.URL
	return f
}

// Repo creates an empty repository at project, such as "group/app", that
// accepts pushes, and returns its clone URL.
func (f *GitLabHost) Repo(t testing.TB, project string) string {
	t.Helper()
	dir := filepath.Join(f.root, filepath.FromSlash(project)+".git")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	Git(t, dir, "init", "-q", "--bare")
	Git(t, dir, "config", "http.receivepack", "true")
	return f.URL + "/" + project + ".git"
}
