package telegram

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/test/fixtures"
)

const token = "123456:test-token"

// newFake returns a fake Bot API and an output that talks to it.
func newFake(t *testing.T) (*fixtures.Telegram, *Telegram) {
	t.Helper()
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
	assert.Equal(t, "https://api.telegram.org/bot"+token, tg.api)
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
