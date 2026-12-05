package bot_test

import (
	"context"
	"errors"
	"sync"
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
	f, _ := startIn(t, t.TempDir(), commands)
	return f
}

// startIn is start with the bot's state dir, and returns a client of the
// fake too.
func startIn(t *testing.T, state string, commands map[string]bot.Command) (*fixtures.Telegram, *botapi.Client) {
	t.Helper()
	f := fixtures.NewTelegram(t, token)
	api := botapi.New(token, f.URL)
	b := &bot.Bot{API: api, ChatID: 42, State: state, Commands: commands}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- b.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})
	return f, api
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

func TestRunHandsAButtonPressToTheRunThatAsked(t *testing.T) {
	state := t.TempDir()
	f, api := startIn(t, state, nil)
	_, err := api.Call(t.Context(), "sendMessage", map[string]any{"chat_id": 42, "text": "gitlab is not reachable.",
		"reply_markup": map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "Skip", "callback_data": "skip"}}}}})
	require.NoError(t, err)

	f.Press(1, "skip")

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	got, err := bot.WaitAnswer(ctx, state, 1)
	require.NoError(t, err)
	assert.Equal(t, "skip", got)
	assert.Equal(t, []string{"cb2"}, f.Answered())
}

func TestRunningReportsARunningBot(t *testing.T) {
	state := t.TempDir()
	assert.False(t, bot.Running(state))
	startIn(t, state, nil)

	assert.Eventually(t, func() bool { return bot.Running(state) }, 5*time.Second, 5*time.Millisecond)
	second := &bot.Bot{API: botapi.New(token, "http://127.0.0.1:0"), ChatID: 42, State: state}
	assert.ErrorIs(t, second.Run(t.Context()), bot.ErrRunning)
}

func TestRunSaysSoWhenACommandHasNothingToShow(t *testing.T) {
	f := start(t, map[string]bot.Command{"today": func(context.Context, string) (string, error) { return "", nil }})

	f.Say(42, "/today")

	assert.Equal(t, "Nothing to show.", waitSent(t, f, 1)[0].Text)
}

func TestRunStartsWhileRunningIsChecked(t *testing.T) {
	state := t.TempDir()
	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	defer func() { stop(); wg.Wait() }()
	for range 4 {
		wg.Go(func() {
			for ctx.Err() == nil {
				bot.Running(state)
			}
		})
	}

	for range 200 {
		stopped, cancel := context.WithCancel(t.Context())
		cancel()
		b := &bot.Bot{API: botapi.New(token, "http://127.0.0.1:0"), ChatID: 42, State: state}
		require.NoError(t, b.Run(stopped))
	}
}

func TestRunStoppedAtOnceLetsGoOfTheRunningFile(t *testing.T) {
	state := t.TempDir()
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	b := &bot.Bot{API: botapi.New(token, "http://127.0.0.1:0"), ChatID: 42, State: state}

	require.NoError(t, b.Run(stopped))

	assert.False(t, bot.Running(state))
}

func TestRunStopsCleanlyWithAReplyInFlight(t *testing.T) {
	f := fixtures.NewTelegram(t, token)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	b := &bot.Bot{API: botapi.New(token, f.URL), ChatID: 42, State: t.TempDir(),
		Commands: map[string]bot.Command{"status": func(context.Context, string) (string, error) {
			stop()
			return "Events today: 3", nil
		}}}
	f.Say(42, "/status")

	assert.NoError(t, b.Run(ctx))
}
