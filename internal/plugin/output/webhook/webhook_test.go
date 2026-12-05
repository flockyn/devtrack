package webhook_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/internal/plugin/output/webhook"
)

var report = output.Report{
	Day:     time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC),
	Path:    "logs/2026/2026-12-01.md",
	Content: []byte("# Log\n\n## Tuesday\n\n- standup\n"),
	Section: []byte("## Tuesday\n\n- standup\n"),
}

// received is one request the test server got.
type received struct {
	header http.Header
	body   []byte
}

// server records the requests it gets and answers them with status.
func server(t *testing.T, status int) (*httptest.Server, *[]received) {
	t.Helper()
	var got []received
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		got = append(got, received{header: r.Header.Clone(), body: body})
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestPublishPostsTheReportSigned(t *testing.T) {
	srv, got := server(t, http.StatusNoContent)
	o, err := webhook.New(config.Section{"type": "webhook", "url": srv.URL + "/hook", "secret": "s3cret"})
	require.NoError(t, err)

	require.NoError(t, o.Publish(t.Context(), report))

	require.Len(t, *got, 1)
	req := (*got)[0]
	assert.Equal(t, "application/json", req.header.Get("Content-Type"))
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write(req.body)
	assert.Equal(t, "sha256="+hex.EncodeToString(mac.Sum(nil)), req.header.Get("X-DevTrack-Signature"))
	var payload map[string]string
	require.NoError(t, json.Unmarshal(req.body, &payload))
	assert.Equal(t, map[string]string{
		"day":     "2026-12-01",
		"path":    "logs/2026/2026-12-01.md",
		"section": "## Tuesday\n\n- standup\n",
		"content": "# Log\n\n## Tuesday\n\n- standup\n",
	}, payload)
}

func TestPublishWithoutASecretSendsNoSignature(t *testing.T) {
	srv, got := server(t, http.StatusOK)
	o, err := webhook.New(config.Section{"type": "webhook", "url": srv.URL})
	require.NoError(t, err)

	require.NoError(t, o.Publish(t.Context(), report))

	require.Len(t, *got, 1)
	assert.NotContains(t, (*got)[0].header, "X-Devtrack-Signature")
}

func TestPublishFailsOnAStatusOtherThan2xx(t *testing.T) {
	srv, _ := server(t, http.StatusBadGateway)
	o, err := webhook.New(config.Section{"type": "webhook", "url": srv.URL})
	require.NoError(t, err)

	err = o.Publish(t.Context(), report)

	assert.EqualError(t, err, "webhook: 502 Bad Gateway")
}

func TestPublishWithoutAReportPostsNothing(t *testing.T) {
	srv, got := server(t, http.StatusOK)
	o, err := webhook.New(config.Section{"type": "webhook", "url": srv.URL})
	require.NoError(t, err)

	require.NoError(t, o.Publish(t.Context(), output.Report{Day: report.Day}))

	assert.Empty(t, *got)
}
