package pipeline_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/archive"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/internal/plugin/output"
	remotemode "github.com/flockyn/devtrack/internal/remote"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/internal/webhook"
	"github.com/flockyn/devtrack/test/fixtures"
	llms "github.com/flockyn/devtrack/test/mocks/llm"
	outputs "github.com/flockyn/devtrack/test/mocks/output"
)

// newDaily returns a local run of day over a store holding one note, with
// the lookup skipped and pushes recorded in pushed.
func newDaily(t *testing.T) (d *pipeline.Daily, log *bytes.Buffer, pushed *[]time.Time) {
	t.Helper()
	dir := t.TempDir()
	s := store.New(platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}, time.UTC)
	require.NoError(t, s.Append(t.Context(), event.Event{Type: event.Note, Time: day.Add(9 * time.Hour), Kind: "work", Text: "standup"}.Sealed()))
	log, pushed = &bytes.Buffer{}, &[]time.Time{}
	d = &pipeline.Daily{
		Day:    day.Add(18 * time.Hour),
		Mode:   config.ModeLocal,
		Store:  s,
		Lookup: pipeline.Lookup{Skip: true},
		Push: func(_ context.Context, through time.Time) error {
			*pushed = append(*pushed, through)
			return nil
		},
		Reporter: newReporter(t),
		Log:      log,
	}
	return d, log, pushed
}

func TestDailyCollectsLooksUpAndPushesTheDay(t *testing.T) {
	d, log, pushed := newDaily(t)

	require.NoError(t, d.Run(t.Context()))

	require.Len(t, d.Events, 1)
	assert.Equal(t, "standup", d.Events[0].Text)
	assert.Equal(t, []string{"lookup skipped on request"}, d.Found.Notes)
	assert.Equal(t, []time.Time{d.Day}, *pushed)
	assert.Regexp(t, `^collect: 1 events\n`+
		`collect: done in \S+\n`+
		`lookup: note: lookup skipped on request\n`+
		`lookup: done in \S+\n`+
		`push: done in \S+\n`+
		`summarize: done in \S+\n$`, log.String())
}

func TestDailySummarizesTheDay(t *testing.T) {
	d, _, _ := newDaily(t)

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, "logs/2026/2026_W10_Mar_02-Mar_06.md", d.Summary.Path)
	assert.Equal(t, "## Monday - Mar_02\n\n**✅ Done**\n\n- **standup** · 09:00\n", string(d.Summary.Section))
}

func TestDailyGivesTheLLMTheDaysCommitChanges(t *testing.T) {
	d, _, _ := newDaily(t)
	r := diffs.Record{V: 1, Repo: "app", SHA: "aaaaaaa", Mode: "stats", Body: "Sign out cleanly.", Why: "diffs.mode",
		Files: []diffs.File{{Path: "auth/session.go", Add: 3}}}
	require.NoError(t, d.Store.AppendDiffs(t.Context(), day.Add(9*time.Hour), r))
	model := llms.NewMockLLM(t)
	model.EXPECT().Complete(mock.Anything, mock.Anything, mock.MatchedBy(func(p string) bool {
		return strings.Contains(p, `{"v":1,"repo":"app","sha":"aaaaaaa","mode":"stats","body":"Sign out cleanly.","files":[{"path":"auth/session.go","add":3,"del":0}]}`+"\n")
	})).Return("## Monday - Mar_02\n\n**✅ Done**\n\n- **standup** · 09:00\n", nil).Once()
	d.Reporter.Merger.LLM = model

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []diffs.Record{r}, d.Diffs)
	assert.False(t, d.Summary.Fallback)
}

func TestDailyWithoutEventsMakesNoSummary(t *testing.T) {
	d, log, _ := newDaily(t)
	d.Day = d.Day.AddDate(0, 0, 1)

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, pipeline.Summary{}, d.Summary)
	assert.Contains(t, log.String(), "summarize: no events; no report\n")
}

func TestDailyWithOnlyCheckoutsMakesNoSummary(t *testing.T) {
	d, log, _ := newDaily(t)
	next := day.AddDate(0, 0, 1)
	d.Day = next.Add(18 * time.Hour)
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Checkout, Time: next.Add(9 * time.Hour), Repo: "app", Branch: "main"}.Sealed()))

	require.NoError(t, d.Run(t.Context()))

	assert.Empty(t, d.Events)
	assert.Contains(t, log.String(), "collect: 0 events\n")
	assert.Equal(t, pipeline.Summary{}, d.Summary)
	assert.Contains(t, log.String(), "summarize: no events; no report\n")
}

func TestDailyLooksUpNoBranchOnlyCheckedOut(t *testing.T) {
	d, _, _ := newDaily(t)
	for _, e := range []event.Event{
		{Type: event.Push, Time: day.Add(10 * time.Hour), Remote: remote, Branch: "feature"},
		{Type: event.Checkout, Time: day.Add(11 * time.Hour), Remote: remote, Branch: "main"},
	} {
		require.NoError(t, d.Store.Append(t.Context(), e.Sealed()))
	}
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, d.Day, []host.Branch{{Remote: remote, Name: "feature"}}).Return(nil, nil)
	d.Lookup = pipeline.Lookup{Hosts: []pipeline.Target{{Host: h}}}

	require.NoError(t, d.Run(t.Context()))
}

func TestDailyKeepsAndLogsTheChangesFound(t *testing.T) {
	d, log, _ := newDaily(t)
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: day.Add(10 * time.Hour), Remote: remote, Branch: "feature"}.Sealed()))
	change := host.Change{Number: 12, Title: "Fix login", State: "merged", URL: "https://gitlab.example.com/team/app/-/merge_requests/12"}
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, d.Day, mock.Anything).Return([]host.Change{change}, nil)
	d.Lookup = pipeline.Lookup{Hosts: []pipeline.Target{{Host: h}}}

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []host.Change{change}, d.Found.Changes)
	assert.Contains(t, log.String(), "lookup: change #12 merged: Fix login "+change.URL+"\n")
}

func TestDailyWarnsOfEachHostWhoseCertificateIsNotChecked(t *testing.T) {
	d, log, _ := newDaily(t)
	d.Lookup.Hosts = []pipeline.Target{
		{Name: "https://gitlab.example.com", Unverified: true},
		{Name: "github"},
	}

	require.NoError(t, d.Run(t.Context()))

	assert.Contains(t, log.String(),
		"lookup: warning: https://gitlab.example.com has ssl_verify = false; its certificate is not checked\n")
	assert.NotContains(t, log.String(), "github has ssl_verify")
}

func TestDailyLogsTheWaitForAVPNHost(t *testing.T) {
	d, log, _ := newDaily(t)
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: day.Add(10 * time.Hour), Remote: remote, Branch: "feature"}.Sealed()))
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, d.Day, mock.Anything).Return(nil, nil)
	d.Lookup, _ = vpnLookup(1, vpnHost(h))

	require.NoError(t, d.Run(t.Context()))

	assert.Contains(t, log.String(), "lookup: "+waitingLine+"\n"+
		"lookup: gitlab is reachable, looking up changes\n")
}

func TestDailyPushesEvenWhenTheLookupFails(t *testing.T) {
	d, log, pushed := newDaily(t)
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: day.Add(10 * time.Hour), Remote: remote, Branch: "feature"}.Sealed()))
	d.Lookup = pipeline.Lookup{Hosts: []pipeline.Target{{Host: failingHost(t)}}}

	err := d.Run(t.Context())

	require.ErrorIs(t, err, pipeline.ErrPartial)
	assert.EqualError(t, err, "partly failed: lookup: 401 Unauthorized")
	assert.Equal(t, []time.Time{d.Day}, *pushed)
	assert.Equal(t, []string{"lookup failed: 401 Unauthorized"}, d.Found.Notes)
	assert.Regexp(t, `lookup: failed after \S+: 401 Unauthorized\npush: done in`, log.String())
}

func TestDailyFailsWholeWhenThePushFails(t *testing.T) {
	d, _, _ := newDaily(t)
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: day.Add(10 * time.Hour), Remote: remote, Branch: "feature"}.Sealed()))
	d.Lookup = pipeline.Lookup{Hosts: []pipeline.Target{{Host: failingHost(t)}}}
	d.Push = func(context.Context, time.Time) error { return errors.New("remote rejected") }

	err := d.Run(t.Context())

	require.EqualError(t, err, "push: remote rejected")
	assert.NotErrorIs(t, err, pipeline.ErrPartial)
}

func TestDailyStopsWhenItCannotCollect(t *testing.T) {
	d, _, pushed := newDaily(t)
	path := d.Store.Path(d.Day)
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.Mkdir(path, 0o700))

	err := d.Run(t.Context())

	require.ErrorContains(t, err, "collect: ")
	assert.NotErrorIs(t, err, pipeline.ErrPartial)
	assert.Empty(t, *pushed)
}

func TestDailyArchivesLastInEitherMode(t *testing.T) {
	for _, mode := range []string{config.ModeLocal, config.ModeRemote} {
		t.Run(mode, func(t *testing.T) {
			d, log, _ := newDaily(t)
			d.Mode = mode
			var at []time.Time
			d.Archive = func(_ context.Context, now time.Time) (archive.Plan, error) {
				at = append(at, now)
				return archive.Plan{Year: 2025, Zip: "archive/2025.zip", Files: []string{"a", "b"}}, nil
			}

			require.NoError(t, d.Run(t.Context()))

			assert.Equal(t, []time.Time{d.Day}, at)
			assert.Regexp(t, `archive: 2 files of 2025 in archive/2025.zip\narchive: done in \S+\n$`, log.String())
		})
	}
}

func TestDailyArchivesAfterAFailedLookup(t *testing.T) {
	d, _, _ := newDaily(t)
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: day.Add(10 * time.Hour), Remote: remote, Branch: "feature"}.Sealed()))
	d.Lookup = pipeline.Lookup{Hosts: []pipeline.Target{{Host: failingHost(t)}}}
	archived := false
	d.Archive = func(context.Context, time.Time) (archive.Plan, error) {
		archived = true
		return archive.Plan{}, nil
	}

	require.ErrorIs(t, d.Run(t.Context()), pipeline.ErrPartial)
	assert.True(t, archived)
}

func TestDailyOnlyPartlyFailsWhenTheArchiveFails(t *testing.T) {
	d, _, _ := newDaily(t)
	d.Archive = func(context.Context, time.Time) (archive.Plan, error) { return archive.Plan{}, archive.ErrCorrupt }

	err := d.Run(t.Context())

	require.ErrorIs(t, err, pipeline.ErrPartial)
	assert.ErrorIs(t, err, archive.ErrCorrupt)
}

// failingHost returns a host whose lookup fails.
func failingHost(t *testing.T) host.Host {
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("401 Unauthorized"))
	return h
}

func TestDailyInRemoteModeCallsTheWebhookAfterThePush(t *testing.T) {
	d, log, pushed := newDaily(t)
	d.Mode = config.ModeRemote
	for _, e := range []event.Event{
		{Type: event.Commit, Time: day.Add(10 * time.Hour), Repo: "api", Branch: "feature"},
		{Type: event.Commit, Time: day.Add(11 * time.Hour), Repo: "api", Branch: "main"},
		{Type: event.Commit, Time: day.Add(12 * time.Hour), Repo: "api", Branch: "feature"},
	} {
		require.NoError(t, d.Store.Append(t.Context(), e.Sealed()))
	}
	var sent []remotemode.Payload
	d.Notify = func(_ context.Context, p remotemode.Payload) error {
		assert.Len(t, *pushed, 1, "pushed before the webhook")
		sent = append(sent, p)
		return nil
	}

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []remotemode.Payload{{
		Day:    "2026-03-02",
		Events: 4,
		Repos:  []remotemode.Repo{{Name: "api", Branches: []string{"feature", "main"}}},
		Lookup: remotemode.LookupStatus{Notes: []string{"lookup skipped on request"}},
	}}, sent)
	assert.Regexp(t, `push: done in \S+\nwebhook: done in \S+\n$`, log.String())
}

func TestDailyInRemoteModeSkipsTheWebhookWhenThePushStartsTheReport(t *testing.T) {
	d, log, pushed := newDaily(t)
	d.Mode = config.ModeRemote
	d.PushStarts = true
	d.Notify = func(context.Context, remotemode.Payload) error {
		t.Error("called the webhook")
		return nil
	}

	require.NoError(t, d.Run(t.Context()))

	assert.Len(t, *pushed, 1)
	assert.Regexp(t, `push: done in \S+\nwebhook: skipped, the log repo's push starts the report\n$`, log.String())
}

func TestDailyInRemoteModeLeavesCheckoutsOutOfTheWebhook(t *testing.T) {
	d, _, _ := newDaily(t)
	d.Mode = config.ModeRemote
	for _, e := range []event.Event{
		{Type: event.Checkout, Time: day.Add(10 * time.Hour), Repo: "api", Branch: "feature"},
		{Type: event.Commit, Time: day.Add(11 * time.Hour), Repo: "api", Branch: "feature"},
		{Type: event.Checkout, Time: day.Add(12 * time.Hour), Repo: "api", Branch: "main"},
		{Type: event.Checkout, Time: day.Add(13 * time.Hour), Repo: "docs", Branch: "main"},
	} {
		require.NoError(t, d.Store.Append(t.Context(), e.Sealed()))
	}
	var sent []remotemode.Payload
	d.Notify = func(_ context.Context, p remotemode.Payload) error {
		sent = append(sent, p)
		return nil
	}

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []remotemode.Payload{{
		Day:    "2026-03-02",
		Events: 2,
		Repos:  []remotemode.Repo{{Name: "api", Branches: []string{"feature"}}},
		Lookup: remotemode.LookupStatus{Notes: []string{"lookup skipped on request"}},
	}}, sent)
}

func TestDailyInRemoteModeFailsWhenTheWebhookFails(t *testing.T) {
	d, _, _ := newDaily(t)
	d.Mode = config.ModeRemote
	d.Notify = func(context.Context, remotemode.Payload) error { return errors.New("401 Unauthorized") }

	require.EqualError(t, d.Run(t.Context()), "webhook: 401 Unauthorized")
}

func TestLockFailsAtOnceWhileAnotherRunHoldsIt(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	held, err := pipeline.Lock(state)
	require.NoError(t, err)

	_, err = pipeline.Lock(state)
	require.ErrorIs(t, err, pipeline.ErrRunning)

	require.NoError(t, held.Close())
	again, err := pipeline.Lock(state)
	require.NoError(t, err)
	require.NoError(t, again.Close())
}

func TestRecordRunKeepsWhenAndHowTheRunEnded(t *testing.T) {
	tests := map[string]struct {
		err  error
		want string
	}{
		"ok":      {nil, "ok"},
		"partial": {fmt.Errorf("%w: lookup: offline", pipeline.ErrPartial), "partial"},
		"failed":  {errors.New("push: rejected"), "failed"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			state := filepath.Join(t.TempDir(), "state")
			started := time.Date(2026, 12, 5, 17, 0, 0, 0, time.UTC)

			require.NoError(t, pipeline.RecordRun(state, started, tt.err))

			last, err := pipeline.ReadLastRun(state)
			require.NoError(t, err)
			assert.True(t, started.Equal(last.At), "want %v, got %v", started, last.At)
			assert.Equal(t, tt.want, last.Outcome)
		})
	}
}

func TestReadLastRunBeforeAnyRun(t *testing.T) {
	last, err := pipeline.ReadLastRun(t.TempDir())
	require.NoError(t, err)
	assert.Equal(t, pipeline.LastRun{}, last)
}

func TestDailyWithoutAPushOnlySummarizes(t *testing.T) {
	d, log, _ := newDaily(t)
	d.Push = nil

	require.NoError(t, d.Run(t.Context()))

	assert.NotEmpty(t, d.Summary.Section)
	assert.NotContains(t, log.String(), "push:")
}

func TestDailyPublishesTheReportToTheOutputs(t *testing.T) {
	d, log, _ := newDaily(t)
	o := outputs.NewMockOutput(t)
	d.Outputs = []output.Output{o}
	o.EXPECT().Publish(mock.Anything, mock.Anything).Return(nil)

	require.NoError(t, d.Run(t.Context()))

	o.AssertCalled(t, "Publish", mock.Anything, output.Report{
		Day: d.Day, Path: d.Summary.Path, Content: d.Summary.Doc, Section: d.Summary.Section,
		Generated: d.Summary.Generated,
	})
	assert.NotEmpty(t, d.Summary.Generated)
	assert.Regexp(t, `summarize: done in \S+\noutputs: done in \S+\n$`, log.String())
}

func TestDailyWithoutASummaryPublishesNoReport(t *testing.T) {
	d, _, _ := newDaily(t)
	d.Day = d.Day.AddDate(0, 0, 1)
	o := outputs.NewMockOutput(t)
	d.Outputs = []output.Output{o}
	o.EXPECT().Publish(mock.Anything, output.Report{Day: d.Day}).Return(nil)

	require.NoError(t, d.Run(t.Context()))
}

func TestDailyFailsWhenAnOutputFails(t *testing.T) {
	d, _, _ := newDaily(t)
	o := outputs.NewMockOutput(t)
	d.Outputs = []output.Output{o}
	o.EXPECT().Publish(mock.Anything, mock.Anything).Return(errors.New("push rejected"))

	assert.EqualError(t, d.Run(t.Context()), "outputs: push rejected")
}

func TestDailyInRemoteModeRunsNoOutputs(t *testing.T) {
	d, _, _ := newDaily(t)
	d.Mode = config.ModeRemote
	d.Outputs = []output.Output{outputs.NewMockOutput(t)}

	require.NoError(t, d.Run(t.Context()))
}

// alertingOutput is an output that can also alert.
type alertingOutput struct {
	*outputs.MockOutput
	*outputs.MockAlerter
}

func newAlertingOutput(t *testing.T) alertingOutput {
	return alertingOutput{outputs.NewMockOutput(t), outputs.NewMockAlerter(t)}
}

func TestDailyAlertsTheOutputsOfAPartialRun(t *testing.T) {
	d, _, _ := newDaily(t)
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: day.Add(10 * time.Hour), Remote: remote, Branch: "feature"}.Sealed()))
	d.Lookup = pipeline.Lookup{Hosts: []pipeline.Target{{Host: failingHost(t)}}}
	o := newAlertingOutput(t)
	o.MockOutput.EXPECT().Publish(mock.Anything, mock.Anything).Return(nil).Once()
	o.MockAlerter.EXPECT().Alert(mock.Anything, "devtrack daily 2026-03-02: partly failed: lookup: 401 Unauthorized").Return(nil).Once()
	d.Outputs = []output.Output{o}

	require.ErrorIs(t, d.Run(t.Context()), pipeline.ErrPartial)
}

func TestDailyAlertsTheOutputsOfAFailedRunAndLogsAFailedAlert(t *testing.T) {
	d, log, _ := newDaily(t)
	d.Push = func(context.Context, time.Time) error { return errors.New("remote rejected") }
	o := newAlertingOutput(t)
	o.MockAlerter.EXPECT().Alert(mock.Anything, "devtrack daily 2026-03-02: push: remote rejected").Return(errors.New("offline")).Once()
	d.Outputs = []output.Output{o}

	require.EqualError(t, d.Run(t.Context()), "push: remote rejected")
	assert.Contains(t, log.String(), "alert: failed: offline\n")
}

func TestDailyGoesOnWithoutTheLookupWhenSkippedOnTelegram(t *testing.T) {
	t.Setenv("DEVTRACK_HOME", t.TempDir()) // where a running bot would be
	d, _, pushed := newDaily(t)
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: day.Add(10 * time.Hour), Remote: remote, Branch: "feature"}.Sealed()))
	tg := fixtures.NewTelegram(t, "123456:test-token")
	tg.PressOnAsk("skip")
	d.Lookup = pipeline.Lookup{
		Hosts:    []pipeline.Target{vpnHost(owning(t))},
		Deadline: time.Now().Add(time.Hour),
		Reach:    func(context.Context, string) error { return errors.New("no route to host") },
		Sleep: func(ctx context.Context, _ time.Duration) error {
			select {
			case <-ctx.Done(): // the answer ends the sleep
				return ctx.Err()
			case <-time.After(5 * time.Second):
				return errors.New("no answer while waiting")
			}
		},
	}
	cfg := config.Default()
	cfg.Outputs = []config.Section{{"type": "telegram", "token": "123456:test-token", "chat_id": int64(42), "base_url": tg.URL}}
	require.NoError(t, d.UseOutputs(&cfg))

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []string{"gitlab: lookup skipped by the user, not reachable: no route to host"}, d.Found.Notes)
	assert.Equal(t, []time.Time{d.Day}, *pushed)
	sent := tg.Sent()
	require.Len(t, sent, 2)
	assert.Contains(t, sent[0].Text, "gitlab is not reachable")
	assert.Equal(t, string(d.Summary.Section), sent[1].Text)
}

func TestDailySendsTheReportToTheConfiguredWebhookAndFileOutputs(t *testing.T) {
	d, _, _ := newDaily(t)
	var posted struct{ Day, Section string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&posted))
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Outputs = []config.Section{{"type": "webhook", "url": srv.URL}, {"type": "file", "path": dir}}
	require.NoError(t, d.UseOutputs(&cfg))

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, "2026-03-02", posted.Day)
	assert.Equal(t, string(d.Summary.Section), posted.Section)
	got, err := os.ReadFile(filepath.Join(dir, filepath.Base(d.Summary.Path)))
	require.NoError(t, err)
	assert.Equal(t, d.Summary.Doc, got)
}

func TestDailyInRemoteModeSkipsOnTheDecisionEndpointAndCallsTheSignedWebhook(t *testing.T) {
	d, _, pushed := newDaily(t)
	d.Mode = config.ModeRemote
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: day.Add(10 * time.Hour), Repo: "api", Remote: remote, Branch: "feature"}.Sealed()))
	n := fixtures.NewN8n(t, webhook.SignatureHeader, func(b []byte) string { return webhook.Sign("s3cret", b) })
	n.Decide("skip")
	tg := fixtures.NewTelegram(t, "123456:test-token")
	d.Lookup = pipeline.Lookup{
		Hosts:    []pipeline.Target{vpnHost(owning(t))},
		Deadline: time.Now().Add(time.Hour),
		Reach:    func(context.Context, string) error { return errors.New("no route to host") },
		Sleep: func(ctx context.Context, _ time.Duration) error {
			select {
			case <-ctx.Done(): // the answer ends the sleep
				return ctx.Err()
			case <-time.After(5 * time.Second):
				return errors.New("no answer while waiting")
			}
		},
	}
	cfg := config.Default()
	cfg.Pipeline = config.Pipeline{Mode: config.ModeRemote, Remote: config.Remote{Webhook: n.Webhook(), Secret: "s3cret"}}
	cfg.Outputs = []config.Section{{"type": "telegram", "token": "123456:test-token", "chat_id": int64(42), "base_url": tg.URL}}
	require.NoError(t, d.UseOutputs(&cfg))
	require.NoError(t, d.UseRemote(&cfg))

	require.NoError(t, d.Run(t.Context()))

	note := "gitlab: lookup skipped by the user, not reachable: no route to host"
	assert.Equal(t, []string{note}, d.Found.Notes)
	assert.Equal(t, []string{"date=2026-03-02"}, n.Polls())
	assert.Empty(t, tg.Sent(), "asked through n8n, not Telegram")
	assert.Equal(t, []time.Time{d.Day}, *pushed)
	require.Len(t, n.Received(), 1)
	assert.JSONEq(t, `{"v":1,"day":"2026-03-02","events":2,"repos":[{"name":"api","branches":["feature"]}],"lookup":{"changes":0,"notes":["`+note+`"]}}`,
		string(n.Received()[0]))
}

func TestUseRemoteInLocalModeLeavesTheRunAlone(t *testing.T) {
	d, _, _ := newDaily(t)
	cfg := config.Default()
	cfg.Pipeline.Remote = config.Remote{Webhook: "https://n8n.example.com/webhook/devtrack/daily"}

	require.NoError(t, d.UseRemote(&cfg))

	assert.Nil(t, d.Notify)
	assert.Nil(t, d.Lookup.Asker)
}

// reportedAt is when the runs that report day in the tests read its events.
var reportedAt = day.Add(17 * time.Hour)

// clock returns a clock stopped at at.
func clock(at time.Time) func() time.Time {
	return func() time.Time { return at }
}

func TestDailyRecordsEachDayWhenItReadItsEvents(t *testing.T) {
	d, _, _ := newDaily(t)
	d.State = t.TempDir()
	require.NoError(t, d.Run(t.Context()))
	d.Day = d.Day.AddDate(0, 0, 1)
	lateNote(t, d, day)
	now := time.Now().Add(2 * time.Hour)
	d.Now = func() time.Time {
		now = now.Add(time.Minute)
		return now
	}

	require.NoError(t, d.Run(t.Context()))

	got := reported(t, d)
	assert.True(t, got["2026-03-03"].After(got["2026-03-02"]), "the run's own day %v is read after the caught-up day %v", got["2026-03-03"], got["2026-03-02"])
}

// reported returns the days recorded as reported in d's state dir.
func reported(t *testing.T, d *pipeline.Daily) map[string]time.Time {
	t.Helper()
	got, err := pipeline.ReadReported(d.State)
	require.NoError(t, err)
	return got
}

func TestDailyRecordsWhenItReportedTheDay(t *testing.T) {
	d, _, _ := newDaily(t)
	d.State = t.TempDir()
	d.Now = clock(reportedAt)

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, map[string]time.Time{"2026-03-02": reportedAt}, reported(t, d))
}

func TestDailyRecordsNoReportOfADayItDidNotFinish(t *testing.T) {
	tests := map[string]func(t *testing.T, d *pipeline.Daily){
		"failed": func(_ *testing.T, d *pipeline.Daily) {
			d.Push = func(context.Context, time.Time) error { return errors.New("remote rejected") }
		},
		"summarize failed": func(_ *testing.T, d *pipeline.Daily) {
			d.Reporter.Filename = "{{"
		},
	}
	for name, fail := range tests {
		t.Run(name, func(t *testing.T) {
			d, _, _ := newDaily(t)
			d.State = t.TempDir()
			d.Now = clock(reportedAt)
			fail(t, d)

			require.Error(t, d.Run(t.Context()))

			assert.Empty(t, reported(t, d))
		})
	}
}

func TestDailyRecordsTheReportThatWentOutDespiteAFailedLookup(t *testing.T) {
	for _, mode := range []string{config.ModeLocal, config.ModeRemote} {
		t.Run(mode, func(t *testing.T) {
			d, _, _ := newDaily(t)
			d.State = t.TempDir()
			d.Now = clock(reportedAt)
			if mode == config.ModeRemote {
				remoteDaily(t, d)
			}
			require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: day.Add(10 * time.Hour), Remote: remote, Branch: "feature"}.Sealed()))
			d.Lookup = pipeline.Lookup{Hosts: []pipeline.Target{{Host: failingHost(t)}}}

			require.ErrorIs(t, d.Run(t.Context()), pipeline.ErrPartial)

			assert.Equal(t, map[string]time.Time{"2026-03-02": reportedAt}, reported(t, d))
		})
	}
}

func TestDailyForgetsTheReportsOfDaysItNoLongerCatchesUp(t *testing.T) {
	d, _, _ := newDaily(t)
	d.State = t.TempDir()
	d.Now = clock(reportedAt)
	own := d.Day
	for _, back := range []int{8, 7, 0} {
		d.Day = own.AddDate(0, 0, -back)
		require.NoError(t, d.Run(t.Context()))
	}

	assert.Equal(t, map[string]time.Time{"2026-02-23": reportedAt, "2026-03-02": reportedAt}, reported(t, d))
}

func TestDailyRecordsTheReportEvenWhenOnlyTheArchiveFails(t *testing.T) {
	d, _, _ := newDaily(t)
	d.State = t.TempDir()
	d.Now = clock(reportedAt)
	d.Archive = func(context.Context, time.Time) (archive.Plan, error) { return archive.Plan{}, archive.ErrCorrupt }

	require.ErrorIs(t, d.Run(t.Context()), pipeline.ErrPartial)

	assert.Equal(t, map[string]time.Time{"2026-03-02": reportedAt}, reported(t, d))
}

// reportedDaily returns a local run of the day after day, whose state dir
// records day as reported now, an hour after its events were written, and
// the reports its output publishes.
func reportedDaily(t *testing.T) (d *pipeline.Daily, log *bytes.Buffer, published *[]output.Report) {
	t.Helper()
	d, log, _ = newDaily(t)
	d.State = t.TempDir()
	require.NoError(t, d.Run(t.Context()))
	before := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(d.Store.Path(day), before, before))
	d.Day = d.Day.AddDate(0, 0, 1)
	log.Reset()
	published = &[]output.Report{}
	o := outputs.NewMockOutput(t)
	o.EXPECT().Publish(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, r output.Report) error {
		*published = append(*published, r)
		return nil
	}).Maybe()
	d.Outputs = []output.Output{o}
	return d, log, published
}

// lateNote adds a note to day at 21:00, written an hour after its report.
func lateNote(t *testing.T, d *pipeline.Daily, day time.Time) {
	t.Helper()
	require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Note, Time: day.Add(21 * time.Hour), Kind: "work", Text: "hotfix"}.Sealed()))
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(d.Store.Path(day), later, later))
}

// days returns the days of reports, as YYYY-MM-DD.
func days(reports []output.Report) []string {
	var out []string
	for _, r := range reports {
		out = append(out, r.Day.Format(time.DateOnly))
	}
	return out
}

func TestDailyCatchesUpADayChangedAfterItsReport(t *testing.T) {
	d, log, published := reportedDaily(t)
	lateNote(t, d, day)
	first := reported(t, d)["2026-03-02"]

	require.NoError(t, d.Run(t.Context()))

	require.Equal(t, []string{"2026-03-02", "2026-03-03"}, days(*published))
	assert.Equal(t, "## Monday - Mar_02\n\n**✅ Done**\n\n- **standup** · 09:00\n- **hotfix** · 21:00\n", string((*published)[0].Section))
	assert.Empty(t, (*published)[1].Section, "the run's own day has no events")
	assert.Regexp(t, `^catch-up: 2026-03-02 changed after its report; rebuilding it\ncollect: 2 events\n`, log.String())
	assert.Contains(t, reported(t, d), "2026-03-03")
	assert.True(t, reported(t, d)["2026-03-02"].After(first), "recorded again")
}

func TestDailyGoesOnPastAFailedCatchUpAndTriesItAgainNextRun(t *testing.T) {
	d, log, _ := reportedDaily(t)
	lateNote(t, d, day)
	first := reported(t, d)["2026-03-02"]
	var published []output.Report
	broken := true
	o := outputs.NewMockOutput(t)
	o.EXPECT().Publish(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, r output.Report) error {
		if broken && r.Day.Day() == 2 {
			return errors.New("drive offline")
		}
		published = append(published, r)
		return nil
	})
	d.Outputs = []output.Output{o}

	err := d.Run(t.Context())

	require.ErrorIs(t, err, pipeline.ErrPartial)
	assert.EqualError(t, err, "partly failed: catch-up 2026-03-02: outputs: drive offline")
	assert.Equal(t, []string{"2026-03-03"}, days(published))
	assert.Contains(t, log.String(), "catch-up: 2026-03-02 failed: outputs: drive offline\n")
	assert.Equal(t, first, reported(t, d)["2026-03-02"], "not recorded")
	assert.Contains(t, reported(t, d), "2026-03-03")

	broken, published = false, nil
	require.NoError(t, d.Run(t.Context()))
	assert.Equal(t, []string{"2026-03-02", "2026-03-03"}, days(published))
}

// twoLateDays makes d's run day the day after day, with day and the day
// before reported and changed since.
func twoLateDays(t *testing.T) (d *pipeline.Daily, log *bytes.Buffer, published *[]output.Report) {
	t.Helper()
	d, log, published = reportedDaily(t)
	own := d.Day
	d.Day = day.AddDate(0, 0, -1)
	require.NoError(t, d.Run(t.Context()))
	d.Day = own
	lateNote(t, d, day.AddDate(0, 0, -1))
	lateNote(t, d, day)
	log.Reset()
	*published = nil
	return d, log, published
}

func TestDailyCatchesUpADayWhoseFileTimeIsCoarserThanItsReport(t *testing.T) {
	d, log, published := reportedDaily(t)
	lateNote(t, d, day)
	coarse := reported(t, d)["2026-03-02"].Add(-time.Second)
	require.NoError(t, os.Chtimes(d.Store.Path(day), coarse, coarse))

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []string{"2026-03-02", "2026-03-03"}, days(*published))
	assert.Contains(t, log.String(), "catch-up: 2026-03-02 changed after its report; rebuilding it\n")
}

func TestDailyCatchesUpADayWhoseDiffsAloneChanged(t *testing.T) {
	d, log, published := reportedDaily(t)
	require.NoError(t, d.Store.AppendDiffs(t.Context(), day, diffs.Record{Repo: "api", SHA: "abc1234", Mode: "stats", Files: []diffs.File{{Path: "main.go", Add: 3}}}))
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(d.Store.DiffsPath(day), later, later))

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []string{"2026-03-02", "2026-03-03"}, days(*published))
	assert.Contains(t, log.String(), "catch-up: 2026-03-02 changed after its report; rebuilding it\n")
}

func TestDailyCatchesUpNoDayOfAnArchivedYear(t *testing.T) {
	d, log, published := reportedDaily(t)
	lateNote(t, d, day)
	d.Archived = func(year int) bool { return year == day.Year() }

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []string{"2026-03-03"}, days(*published))
	assert.NotContains(t, log.String(), "catch-up")
}

// latePushes makes d's run day the day after day, with a push on its day
// and a late one on day, both of a branch on the VPN host gitlab.
func latePushes(t *testing.T) *pipeline.Daily {
	t.Helper()
	d, _, _ := reportedDaily(t)
	for _, at := range []time.Time{day.Add(21 * time.Hour), day.AddDate(0, 0, 1).Add(10 * time.Hour)} {
		require.NoError(t, d.Store.Append(t.Context(), event.Event{Type: event.Push, Time: at, Remote: remote, Branch: "feature"}.Sealed()))
	}
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(d.Store.Path(day), later, later))
	return d
}

func TestDailyAsksOnceARunWhetherToKeepWaitingForAHost(t *testing.T) {
	d := latePushes(t)
	asker := outputs.NewMockAsker(t)
	asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").Return(false, nil).Once()
	l, f := vpnLookup(100, vpnHost(owning(t)))
	f.holdAt = 1
	l.Asker = asker
	d.Lookup = l

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []string{vpnURL}, f.checked, "checked on the caught-up day alone")
	assert.Equal(t, []string{"gitlab: lookup skipped earlier in this run"}, d.Found.Notes)
}

func TestDailyWaitsOnceARunForAHostUnreachableByTheDeadline(t *testing.T) {
	d := latePushes(t)
	l, f := vpnLookup(100, vpnHost(owning(t)))
	l.Deadline = start.Add(90 * time.Second)
	d.Lookup = l

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []string{vpnURL, vpnURL, vpnURL}, f.checked, "one wait, on the caught-up day")
	assert.Equal(t, []string{"gitlab: lookup skipped earlier in this run"}, d.Found.Notes)
}

func TestDailyCatchesUpSeveralLateDaysOldestFirst(t *testing.T) {
	d, log, published := twoLateDays(t)

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []string{"2026-03-01", "2026-03-02", "2026-03-03"}, days(*published))
	assert.Regexp(t, `^catch-up: 2026-03-01 changed after its report; rebuilding it\n(.*\n)*`+
		`catch-up: 2026-03-02 changed after its report; rebuilding it\n`, log.String())
}

func TestDailyFailsWithEveryFailureOfTheRun(t *testing.T) {
	d, _, _ := twoLateDays(t)
	own := d.Day
	o := newAlertingOutput(t)
	o.MockOutput.EXPECT().Publish(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, r output.Report) error {
		if r.Day.Before(own) {
			return errors.New("drive offline")
		}
		return nil
	})
	var alerted string
	o.MockAlerter.EXPECT().Alert(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, text string) error {
		alerted = text
		return nil
	}).Once()
	d.Outputs = []output.Output{o}
	d.Archive = func(context.Context, time.Time) (archive.Plan, error) { return archive.Plan{}, archive.ErrCorrupt }

	err := d.Run(t.Context())

	require.ErrorIs(t, err, pipeline.ErrPartial)
	for _, want := range []string{"catch-up 2026-03-01: outputs: drive offline", "catch-up 2026-03-02: outputs: drive offline", "archive: "} {
		assert.ErrorContains(t, err, want)
		assert.Contains(t, alerted, want)
	}
}

// remoteDaily turns d into a remote mode run whose webhook calls go to sent,
// each after a push through its day.
func remoteDaily(t *testing.T, d *pipeline.Daily) (sent *[]string, pushed *[]string) {
	t.Helper()
	d.Mode = config.ModeRemote
	sent, pushed = &[]string{}, &[]string{}
	d.Push = func(_ context.Context, through time.Time) error {
		*pushed = append(*pushed, through.Format(time.DateOnly))
		return nil
	}
	d.Notify = func(_ context.Context, p remotemode.Payload) error {
		assert.Contains(t, *pushed, p.Day, "pushed before the webhook")
		*sent = append(*sent, p.Day)
		return nil
	}
	return sent, pushed
}

func TestDailyInRemoteModeCallsTheWebhookForTheCaughtUpDayAndItsOwn(t *testing.T) {
	d, log, _ := reportedDaily(t)
	sent, _ := remoteDaily(t, d)
	lateNote(t, d, day)

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []string{"2026-03-02", "2026-03-03"}, *sent)
	assert.Contains(t, log.String(), "catch-up: 2026-03-02 changed after its report; rebuilding it\n")
}

func TestDailyCatchesUpNothingWhenThePushStartsTheReport(t *testing.T) {
	d, log, _ := reportedDaily(t)
	_, pushed := remoteDaily(t, d)
	d.PushStarts = true
	lateNote(t, d, day)

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, []string{"2026-03-03"}, *pushed, "the push holds the changed day")
	assert.NotContains(t, log.String(), "catch-up")
}

func TestDailyCatchesUpOnlyRecentDaysChangedAfterTheirReport(t *testing.T) {
	tests := map[string]func(t *testing.T, d *pipeline.Daily){
		"unchanged since its report": func(*testing.T, *pipeline.Daily) {},
		"older than 7 days": func(t *testing.T, d *pipeline.Daily) {
			lateNote(t, d, day)
			d.Day = d.Day.AddDate(0, 0, 7)
		},
		"never reported": func(t *testing.T, d *pipeline.Daily) {
			lateNote(t, d, day.AddDate(0, 0, -1))
		},
	}
	for name, setUp := range tests {
		t.Run(name, func(t *testing.T) {
			d, log, published := reportedDaily(t)
			setUp(t, d)

			require.NoError(t, d.Run(t.Context()))

			assert.Equal(t, []string{d.Day.Format(time.DateOnly)}, days(*published))
			assert.NotContains(t, log.String(), "catch-up")
		})
	}
}

func TestDailyStartsFromNoReportedDaysWhenTheirFileIsMissingOrUnreadable(t *testing.T) {
	tests := map[string]struct {
		content []byte // nil leaves the file out
		logged  bool
	}{
		"missing": {},
		"empty":   {content: []byte{}, logged: true},
		"corrupt": {content: []byte(`{"2026-03-01":`), logged: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			d, log, _ := newDaily(t)
			d.State = t.TempDir()
			d.Now = clock(reportedAt)
			if tt.content != nil {
				require.NoError(t, os.WriteFile(filepath.Join(d.State, "daily.reported"), tt.content, 0o600))
			}

			require.NoError(t, d.Run(t.Context()))

			assert.Equal(t, map[string]time.Time{"2026-03-02": reportedAt}, reported(t, d))
			assert.Equal(t, tt.logged, strings.Contains(log.String(), "catch-up: cannot read the reported days, starting without them: "), log.String())
		})
	}
}

func TestDailyOnlyPartlyFailsAndStillArchivesWhenItCannotRecordTheReport(t *testing.T) {
	d, log, _ := newDaily(t)
	d.State = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(d.State, "daily.reported", "in-the-way"), 0o700))
	archived := false
	d.Archive = func(context.Context, time.Time) (archive.Plan, error) {
		archived = true
		return archive.Plan{}, nil
	}

	err := d.Run(t.Context())

	require.ErrorIs(t, err, pipeline.ErrPartial)
	assert.ErrorContains(t, err, "record 2026-03-02: ")
	assert.True(t, archived)
	assert.Contains(t, log.String(), "record: 2026-03-02 failed: ")
}
