package telegram

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/bot"
	"github.com/flockyn/devtrack/internal/botapi"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/test/fixtures"
)

const token = "123456:test-token"

// newFake returns a fake Bot API and an output that talks to it.
func newFake(t *testing.T) (*fixtures.Telegram, *Telegram) {
	t.Helper()
	t.Setenv("DEVTRACK_HOME", t.TempDir())
	f := fixtures.NewTelegram(t, token)
	tg, err := New(config.Section{"type": "telegram", "token": token, "chat_id": int64(42), "base_url": f.URL + "/"})
	require.NoError(t, err)
	return f, tg
}

func TestBuildMakesATelegramOutput(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_TELEGRAM_TOKEN", token)
	s := config.Section{"type": "telegram", "token": "env:DEVTRACK_TEST_TELEGRAM_TOKEN", "chat_id": int64(42)}

	got, err := plugin.Build[output.Output](config.KindOutput, s)
	require.NoError(t, err)
	tg, ok := got.(*Telegram)
	require.True(t, ok)
	assert.NotNil(t, tg.api)
	assert.Equal(t, int64(42), tg.chatID)
}

func TestPublishSendsTheDaysSection(t *testing.T) {
	f, tg := newFake(t)

	err := tg.Publish(t.Context(), output.Report{
		Day: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), Path: "logs/w10.md",
		Content: []byte("# Week\n\n## Monday\n\n- standup\n"), Section: []byte("## Monday\n\n- standup\n"),
	})

	require.NoError(t, err)
	assert.Equal(t, []fixtures.TelegramMessage{{ID: 1, ChatID: 42, Text: "## Monday\n\n- standup\n"}}, f.Sent())
}

func TestPublishSplitsALongSectionOnLines(t *testing.T) {
	f, tg := newFake(t)
	a, b := strings.Repeat("a", 3000)+"\n", strings.Repeat("b", 1094)+"\n"
	long := strings.Repeat("c", 5000)
	wide := strings.Repeat("é", 4095)

	err := tg.Publish(t.Context(), output.Report{Section: []byte(a + b + a + long + "\n" + wide + "\n")})

	require.NoError(t, err)
	var got []string
	for _, m := range f.Sent() {
		got = append(got, m.Text)
	}
	assert.Equal(t, []string{a + b, a, strings.Repeat("c", 4096), strings.Repeat("c", 904) + "\n", wide + "\n"}, got)
}

func TestPublishFailsWithTheAPIsDescription(t *testing.T) {
	f, tg := newFake(t)
	f.Fail("Bad Request: chat not found")

	err := tg.Publish(t.Context(), output.Report{Section: []byte("## Monday\n")})

	assert.EqualError(t, err, "telegram sendMessage: Bad Request: chat not found")
}

func TestErrorsDoNotShowTheToken(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	tg, err := New(config.Section{"type": "telegram", "token": token, "chat_id": int64(42), "base_url": srv.URL})
	require.NoError(t, err)

	err = tg.Publish(t.Context(), output.Report{Section: []byte("## Monday\n")})

	require.Error(t, err)
	assert.NotContains(t, err.Error(), token)
}

func TestKeepWaitingAsksWithButtonsAndSkipsOnSkip(t *testing.T) {
	f, tg := newFake(t)
	f.PressOnAsk("skip")
	deadline := time.Now().Add(time.Hour)
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()

	keep, err := tg.KeepWaiting(ctx, "https://gitlab.example.com")

	require.NoError(t, err)
	assert.False(t, keep)
	assert.Equal(t, []fixtures.TelegramMessage{{
		ID: 1, ChatID: 42,
		Text: "https://gitlab.example.com is not reachable. Connect the VPN and keep waiting until " +
			deadline.Format("15:04") + ", or skip its lookup.",
		Buttons: []fixtures.TelegramButton{{Text: "Keep waiting", Data: "keep"}, {Text: "Skip", Data: "skip"}},
	}}, f.Sent())
	assert.Equal(t, []string{"cb2"}, f.Answered())
}

func TestKeepWaitingKeepsWaitingOnKeep(t *testing.T) {
	f, tg := newFake(t)
	f.PressOnAsk("keep")

	keep, err := tg.KeepWaiting(t.Context(), "gitlab")

	require.NoError(t, err)
	assert.True(t, keep)
}

func TestKeepWaitingIgnoresOtherMessagesUntilTheDeadline(t *testing.T) {
	f, tg := newFake(t)
	f.PressOnAsk("skip")
	_, err := tg.KeepWaiting(t.Context(), "gitlab")
	require.NoError(t, err)
	f.PressOnAsk("")
	f.Press(1, "skip")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	_, err = tg.KeepWaiting(ctx, "gitlab")

	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestAlertSendsTheFailure(t *testing.T) {
	f, tg := newFake(t)
	var _ output.Alerter = tg

	require.NoError(t, tg.Alert(t.Context(), "devtrack daily 2026-03-02: push: remote rejected"))

	assert.Equal(t, []fixtures.TelegramMessage{{ID: 1, ChatID: 42, Text: "devtrack daily 2026-03-02: push: remote rejected"}}, f.Sent())
}

func TestPublishWithoutASectionSendsNothing(t *testing.T) {
	f, tg := newFake(t)

	require.NoError(t, tg.Publish(t.Context(), output.Report{Day: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)}))

	assert.Empty(t, f.Sent())
}

func TestAlertGivesUpOnASilentAPIAfterTheRequestTimeout(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(done) })
	tg, err := New(config.Section{"type": "telegram", "token": token, "chat_id": int64(42), "base_url": srv.URL})
	require.NoError(t, err)
	tg.api.Timeout = 50 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	start := time.Now()

	err = tg.Alert(ctx, "devtrack daily 2026-03-02: push: offline")

	require.Error(t, err)
	assert.Less(t, time.Since(start), time.Second)
}

// state returns the state dir of the running test.
func state(t *testing.T) string {
	t.Helper()
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(paths.State, 0o700))
	return paths.State
}

func TestKeepWaitingLeavesTheUpdatesToARunningBot(t *testing.T) {
	f, tg := newFake(t)
	l, err := platform.TryLock(filepath.Join(state(t), bot.RunningFileName))
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	f.PressOnAsk("skip")
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	_, err = tg.KeepWaiting(ctx, "gitlab")

	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, f.Answered())
}

func TestKeepWaitingTakesTheAnswerFromARunningBot(t *testing.T) {
	f, tg := newFake(t)
	b := &bot.Bot{API: botapi.New(token, f.URL), ChatID: 42, State: state(t)}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- b.Run(ctx) }()
	defer func() { stop(); assert.NoError(t, <-done) }()
	require.Eventually(t, func() bool { return bot.Running(b.State) }, 5*time.Second, 5*time.Millisecond)
	f.PressOnAsk("skip")

	keep, err := tg.KeepWaiting(t.Context(), "gitlab")

	require.NoError(t, err)
	assert.False(t, keep)
	assert.Eventually(t, func() bool { return len(f.Answered()) == 1 && f.Answered()[0] == "cb2" }, 5*time.Second, 5*time.Millisecond)
}

func TestArchiveSendsASummary(t *testing.T) {
	f, tg := newFake(t)

	err := tg.Archive(t.Context(), output.Archive{Year: 2025, Path: "archive/2025.zip", Content: []byte("zip"), Files: 3})

	require.NoError(t, err)
	assert.Equal(t, []fixtures.TelegramMessage{
		{ID: 1, ChatID: 42, Text: "Archived 2025: 3 files in archive/2025.zip in the log repo."},
	}, f.Sent())
}
