package remote_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/remote"
	"github.com/flockyn/devtrack/internal/webhook"
	"github.com/flockyn/devtrack/test/fixtures"
)

// payload is the day in the payload fixture.
var payload = remote.Payload{
	Day:    "2026-03-02",
	Events: 5,
	Repos: []remote.Repo{
		{Name: "api", Branches: []string{"main", "feature/login"}},
		{Name: "web", Branches: []string{"fix/header"}},
	},
	Lookup: remote.LookupStatus{
		Changes: 2,
		Notes:   []string{"gitlab.example.com: lookup skipped by the user, not reachable: no route to host"},
	},
}

// newN8n starts a fake n8n that verifies signatures keyed with secret.
func newN8n(t *testing.T, secret string) *fixtures.N8n {
	return fixtures.NewN8n(t, webhook.SignatureHeader, func(b []byte) string { return webhook.Sign(secret, b) })
}

func TestNotifyPostsTheVersionedPayloadSigned(t *testing.T) {
	n := newN8n(t, "s3cret")
	c := remote.Client{Webhook: n.Webhook(), Secret: "s3cret"}

	require.NoError(t, c.Notify(t.Context(), payload))

	require.Len(t, n.Received(), 1)
	assert.JSONEq(t, string(fixtures.Remote(t, "payload.json")), string(n.Received()[0]))
}

func TestNotifyFailsWhenTheReceiverRejectsTheSignature(t *testing.T) {
	n := newN8n(t, "s3cret")
	c := remote.Client{Webhook: n.Webhook(), Secret: "wrong"}

	err := c.Notify(t.Context(), payload)

	require.EqualError(t, err, "webhook: 401 Unauthorized")
	assert.Empty(t, n.Received())
}
