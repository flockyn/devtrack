package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/report"
)

// useReportFile sets up a config, with extra appended, whose log repo holds
// the weekly report of 2026-12-01 with content, and returns the repo and
// the file's path.
func useReportFile(t *testing.T, content, extra string) (repo, path string) {
	t.Helper()
	repo = t.TempDir()
	useNotes(t, "[log_repo]\npath = '"+repo+"'\nremote = 'git@git.example.com:you/log.git'\n"+extra)
	name, err := report.RenderFilename(report.WeeklyDaysFilename, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	return repo, writeFile(t, repo, name, content)
}

// writeFile writes content to the slash-separated path rel under dir and
// returns the file's path.
func writeFile(t *testing.T, dir, rel, content string) string {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestReportPreviewPrintsThePlainListWithoutAnLLM(t *testing.T) {
	doc := "# Weekly Activity Log - W49 (Nov_30 - Dec_04)\n\n## Tuesday - Dec_01\n\n- Called the bank\n"
	_, path := useReportFile(t, doc, "")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)

	out, err := run(t, "dev", "report", "preview", "--date", "2026-12-01")

	require.NoError(t, err)
	assert.Regexp(t, `^## Tuesday - Dec_01\n\n- Called the bank\n\n\*\*✅ Done\*\*\n\n- \*\*Review backlog\*\* · \d{2}:\d{2}\n$`, out)
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, doc, string(got), "preview writes nothing")
}

func TestReportPreviewPrintsTheLLMMerge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prompt, _ := io.ReadAll(r.Body)
		added := regexp.MustCompile(`\*\*Review backlog\*\* · (\d{2}:\d{2})`).FindSubmatch(prompt)
		if !assert.NotNil(t, added, "the prompt gives the note's time") {
			return
		}
		answer := "## Tuesday - Dec_01\n\n- **Review backlog** · " + string(added[1]) + "\n- Called the bank\n"
		_ = json.NewEncoder(w).Encode(map[string]any{"content": []map[string]string{{"type": "text", "text": answer}}})
	}))
	t.Cleanup(srv.Close)
	useReportFile(t, "## Tuesday - Dec_01\n\n- Called the bank\n",
		"[llm]\nprovider = 'anthropic'\napi_key = 'sk-test'\nbase_url = '"+srv.URL+"'\n")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)

	out, err := run(t, "dev", "report", "preview", "--date", "2026-12-01")

	require.NoError(t, err)
	assert.Regexp(t, `^## Tuesday - Dec_01\n\n- \*\*Review backlog\*\* · \d{2}:\d{2}\n- Called the bank\n$`, out)
}
