package remote_test

import (
	"context"
	"testing"
	"time"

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

// decisions returns a poller of n for the payload's day that polls at once.
func decisions(n *fixtures.N8n, secret string) remote.Decisions {
	return remote.Decisions{
		Client: remote.Client{Secret: secret},
		URL:    n.URL + fixtures.N8nDecisionPath,
		Day:    time.Date(2026, 3, 2, 18, 0, 0, 0, time.UTC),
		Every:  time.Millisecond,
	}
}

func TestKeepWaitingHonoursSkipFromTheDecisionEndpoint(t *testing.T) {
	n := newN8n(t, "s3cret")
	n.Decide("skip")

	keep, err := decisions(n, "s3cret").KeepWaiting(t.Context(), "gitlab.example.com")

	require.NoError(t, err)
	assert.False(t, keep)
	assert.Equal(t, []string{"date=2026-03-02"}, n.Polls())
}

func TestKeepWaitingPollsOnThroughKeepAndNoAnswer(t *testing.T) {
	n := newN8n(t, "s3cret")
	n.Decide("keep", "", "keep", "skip")

	keep, err := decisions(n, "s3cret").KeepWaiting(t.Context(), "gitlab.example.com")

	require.NoError(t, err)
	assert.False(t, keep)
	assert.Len(t, n.Polls(), 4)
}

func TestKeepWaitingKeepsWaitingWithoutAnAnswerUntilWithdrawn(t *testing.T) {
	n := newN8n(t, "s3cret")
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	keep, _ := decisions(n, "s3cret").KeepWaiting(ctx, "gitlab.example.com")

	assert.True(t, keep)
	assert.NotEmpty(t, n.Polls())
}
