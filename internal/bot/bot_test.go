package bot_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/bot"
	"github.com/flockyn/devtrack/internal/botapi"
	"github.com/flockyn/devtrack/test/fixtures"
)

const token = "123456:test-token"

// start runs a bot for chat 42 with commands against a fake Bot API until
// the test ends, and returns the fake.
func start(t *testing.T, commands map[string]bot.Command) *fixtures.Telegram {
	t.Helper()
	f := fixtures.NewTelegram(t, token)
	b := &bot.Bot{API: botapi.New(token, f.URL), ChatID: 42, Commands: commands}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- b.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})
	return f
}

// waitSent waits until f has sent n messages and returns them.
func waitSent(t *testing.T, f *fixtures.Telegram, n int) []fixtures.TelegramMessage {
	t.Helper()
	require.Eventually(t, func() bool { return len(f.Sent()) >= n }, 5*time.Second, 5*time.Millisecond)
	return f.Sent()
}

func TestRunAnswersACommandFromTheChat(t *testing.T) {
	var got string
	f := start(t, map[string]bot.Command{"status": func(_ context.Context, arg string) (string, error) {
		got = arg
		return "Events today: 3", nil
	}})

	f.Say(42, "/status now")

	sent := waitSent(t, f, 1)
	assert.Equal(t, "Events today: 3", sent[0].Text)
	assert.Equal(t, int64(42), sent[0].ChatID)
	assert.Equal(t, "now", got)
}

func TestRunAnswersOnlyTheConfiguredChat(t *testing.T) {
	calls := 0
	f := start(t, map[string]bot.Command{"status": func(context.Context, string) (string, error) {
		calls++
		return "Events today: 3", nil
	}})

	f.Say(7, "/status")
	f.Say(42, "/status")

	sent := waitSent(t, f, 1)
	assert.Equal(t, []fixtures.TelegramMessage{{ID: 3, ChatID: 42, Text: "Events today: 3"}}, sent)
	assert.Equal(t, 1, calls)
}

func TestRunListsTheCommandsForAnythingElse(t *testing.T) {
	f := start(t, map[string]bot.Command{"week": nil, "add": nil})

	f.Say(42, "hello")

	assert.Equal(t, "Commands: /add, /week", waitSent(t, f, 1)[0].Text)
}

func TestRunRepliesWithAFailedCommandsError(t *testing.T) {
	f := start(t, map[string]bot.Command{"add": func(context.Context, string) (string, error) {
		return "", errors.New("empty entry")
	}})

	f.Say(42, "/add")
	f.Say(42, "/add again")

	sent := waitSent(t, f, 2)
	assert.Equal(t, "Failed: empty entry", sent[0].Text)
	assert.Equal(t, "Failed: empty entry", sent[1].Text)
}
