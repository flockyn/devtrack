package n8n_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/remote"
)

// webhook returns the webhook node of w that answers method, and its path.
func (w workflow) webhook(t *testing.T, method string) (node, string) {
	t.Helper()
	for _, n := range w.ofType("n8n-nodes-base.webhook") {
		m, _ := n.Parameters["httpMethod"].(string)
		if m == "" {
			m = http.MethodGet
		}
		if m == method {
			path, _ := n.Parameters["path"].(string)
			return n, path
		}
	}
	require.Failf(t, "no webhook", "%s has no %s webhook", w.Name, method)
	return node{}, ""
}

// calls records the method and path of each request and answers skip.
type calls struct {
	mu  sync.Mutex
	got []string
}

func (c *calls) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.got = append(c.got, r.Method+" "+r.URL.Path)
	c.mu.Unlock()
	_, _ = w.Write([]byte(`{"decision":"skip"}`))
}

func TestWebhookPathsMatchRemoteMode(t *testing.T) {
	t.Parallel()
	_, daily := load(t, dailyFile).webhook(t, http.MethodPost)
	decisions := load(t, decisionFile)
	_, poll := decisions.webhook(t, http.MethodGet)
	_, answer := decisions.webhook(t, http.MethodPost)

	c := &calls{}
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	client := remote.Client{Webhook: srv.URL + "/webhook/" + daily, Secret: "s3cret"}
	require.NoError(t, client.Notify(context.Background(), remote.Payload{Day: "2026-03-02"}))
	d := remote.Decisions{Client: client, Day: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), Every: time.Millisecond}
	keep, err := d.KeepWaiting(context.Background(), "host")
	require.NoError(t, err)
	assert.False(t, keep)

	assert.Equal(t, []string{"POST /webhook/" + daily, "GET /webhook/" + poll}, c.got)
	assert.Equal(t, "devtrack/daily", daily)
	assert.Equal(t, poll, answer, "the Skip button posts to the path devtrack polls")
}

func TestWebhooksRespondFromTheWorkflow(t *testing.T) {
	t.Parallel()
	for _, name := range []string{dailyFile, decisionFile} {
		w := load(t, name)
		for _, n := range w.ofType("n8n-nodes-base.webhook") {
			assert.Equal(t, "responseNode", n.Parameters["responseMode"], n.Name)
			assert.NotEmpty(t, n.WebhookID, n.Name)
			if n.Parameters["httpMethod"] == http.MethodPost {
				opts, _ := n.Parameters["options"].(map[string]any)
				assert.Equal(t, true, opts["rawBody"], "%s must keep the raw body to check its signature", n.Name)
			}
		}
	}
}
