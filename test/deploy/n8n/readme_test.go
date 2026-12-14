package n8n_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/webhook"
)

var envPattern = regexp.MustCompile(`\$env\.([A-Z0-9_]+)`)

func TestReadmeCoversTheSetup(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(deployDir(t), "README.md"))
	require.NoError(t, err)
	readme := string(b)

	for _, name := range workflowFiles {
		assert.Contains(t, readme, "`"+name+"`")
		w := load(t, name)
		assert.Contains(t, readme, w.Name, "%s's name", name)
		for _, m := range envPattern.FindAllStringSubmatch(string(w.raw), -1) {
			assert.Contains(t, readme, "`"+m[1]+"`", "%s reads %s", name, m[1])
		}
		for _, n := range w.Nodes {
			for kind := range n.Credentials {
				assert.Contains(t, readme, kind, "%s: %s's credential type", name, n.Name)
			}
		}
	}
	assert.Contains(t, readme, "NODE_FUNCTION_ALLOW_BUILTIN="+strings.Join(builtins, ","))
	assert.Contains(t, readme, webhook.SignatureHeader)
	assert.Contains(t, readme, "https://n8n.example.com/webhook/devtrack/daily")
	assert.Contains(t, readme, "https://n8n.example.com/webhook/devtrack/decision")
}

func TestReadmeAsksForNoDevtrackBinary(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(deployDir(t), "README.md"))
	require.NoError(t, err)
	readme := string(b)
	assert.NotContains(t, readme, "devtrack convert docx")
	assert.NotContains(t, readme, "the `devtrack` binary")
	assert.NotContains(t, readme, "N8N_RESTRICT_FILE_ACCESS_TO", "no node reads or writes files through n8n")
	assert.Contains(t, readme, "Google's converter", "the Drive copy's layout can differ from local mode's")
	assert.Contains(t, readme, "`drive`")
}

func TestReadmeStatesTheDaysAPushMayMiss(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(deployDir(t), "README.md"))
	require.NoError(t, err)
	assert.Contains(t, string(b), "GitHub lists at most 20 commits", "days in later commits are not run")
}

func TestReadmeDescribesTheLogRepoLock(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(deployDir(t), "README.md"))
	require.NoError(t, err)
	readme := string(b)
	for _, want := range []string{
		"`.git/devtrack.lock`", "every 10 seconds", "25 minutes", "20 minutes",
		"rm -rf /data/worklog/.git/devtrack.lock /data/worklog/.git/devtrack.lock.takeover",
	} {
		assert.Contains(t, readme, want)
	}
	assert.NotContains(t, readme, "six minutes")
	assert.Contains(t, readme, "waits for each day's run to end before it starts the next")
	assert.Contains(t, readme, "pick the **DevTrack daily summary** workflow")
}

func TestReadmeSaysWhereToPickTheDriveCredentialInHTTPRequests(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(deployDir(t), "README.md"))
	require.NoError(t, err)
	var row string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "| `googleDriveOAuth2Api` |") {
			row = line
		}
	}
	require.NotEmpty(t, row)
	for _, name := range workflowFiles {
		for _, n := range load(t, name).ofType("n8n-nodes-base.httpRequest") {
			if _, ok := n.Credentials["googleDriveOAuth2Api"]; ok {
				assert.Contains(t, row, "**"+n.Name+"**", "%s: pick the credential under Predefined Credential Type", name)
			}
		}
	}
}
