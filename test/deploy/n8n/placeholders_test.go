package n8n_test

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	urlPattern   = regexp.MustCompile(`https?://[^\s"'<>()\[\]{}\x60]+`)
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	homePattern  = regexp.MustCompile(`/(home|Users)/[A-Za-z]`)
)

// apiHosts are the public APIs the workflows call themselves.
var apiHosts = map[string]bool{"www.googleapis.com": true}

// placeholder reports whether host is example.com or one of its subdomains.
func placeholder(host string) bool {
	return host == "example.com" || strings.HasSuffix(host, ".example.com")
}

// deployFiles returns every file in deploy/n8n and its text.
func deployFiles(t *testing.T) map[string]string {
	t.Helper()
	dir := deployDir(t)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	out := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		require.NoError(t, err)
		out[e.Name()] = string(b)
	}
	return out
}

func TestDeployFilesHoldOnlyPlaceholders(t *testing.T) {
	t.Parallel()
	for name, text := range deployFiles(t) {
		for _, raw := range urlPattern.FindAllString(text, -1) {
			u, err := url.Parse(strings.TrimRight(raw, ".,;:"))
			if assert.NoError(t, err, "%s: %s", name, raw) {
				assert.True(t, placeholder(u.Hostname()) || apiHosts[u.Hostname()], "%s: %s is not an example.com placeholder", name, raw)
			}
		}
		for _, email := range emailPattern.FindAllString(text, -1) {
			_, domain, _ := strings.Cut(email, "@")
			assert.True(t, placeholder(domain), "%s: %s is not an example.com placeholder", name, email)
		}
		assert.NotRegexp(t, homePattern, text, "%s: a home directory", name)
	}
}

func TestWorkflowsHoldNoInstanceData(t *testing.T) {
	t.Parallel()
	for _, name := range workflowFiles {
		w := load(t, name)
		for _, n := range w.Nodes {
			for kind, raw := range n.Credentials {
				var c struct{ ID, Name string }
				require.NoError(t, json.Unmarshal(raw, &c))
				assert.Empty(t, c.ID, "%s: %s's %s credential points at an n8n instance", name, n.Name, kind)
				assert.NotEmpty(t, c.Name)
			}
			if chat, ok := n.Parameters["chatId"]; ok {
				assert.Equal(t, "={{ $('Config').first().json.config.chatId }}", chat, "%s: %s", name, n.Name)
			}
		}
		var raw map[string]any
		require.NoError(t, json.Unmarshal(w.raw, &raw))
		assert.Equal(t, false, raw["active"], name)
		assert.NotContains(t, raw, "id", "%s: a workflow id of an n8n instance", name)
		assert.Empty(t, raw["pinData"], "%s: pinned data", name)
	}
}
