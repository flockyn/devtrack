package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
)

const botToken = "123456:test-token"

// startBot runs devtrack bot for chat 42 of a fake Bot API, with a config
// in Asia/Jakarta plus extra, until the test ends.
func startBot(t *testing.T, extra string) (*fixtures.Telegram, *store.Store) {
	t.Helper()
	f := fixtures.NewTelegram(t, botToken)
	s := useNotes(t, extra+"\n[[outputs]]\ntype = \"telegram\"\ntoken = \""+botToken+"\"\nchat_id = 42\nbase_url = \""+f.URL+"\"\n")
	cmd := NewRootCmd("dev")
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"bot"})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- cmd.ExecuteContext(ctx) }()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-done, out.String())
	})
	return f, s
}

// reply sends text to the bot in chat 42 and returns its reply.
func reply(t *testing.T, f *fixtures.Telegram, text string) string {
	t.Helper()
	n := len(f.Sent())
	f.Say(42, text)
	require.Eventually(t, func() bool { return len(f.Sent()) > n }, 10*time.Second, 5*time.Millisecond)
	return f.Sent()[n].Text
}

func TestBotAddsAMeeting(t *testing.T) {
	f, s := startBot(t, "")

	got := reply(t, f, "/add @ Sprint planning 10:00-11:00")

	evs, err := s.Day(t.Context(), time.Now().In(jakarta))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	e := evs[0]
	assert.Equal(t, event.Note, e.Type)
	assert.Equal(t, "meeting", e.Kind)
	assert.Equal(t, "Sprint planning", e.Text)
	assert.Equal(t, "10:00", e.TimeFrom)
	assert.Equal(t, "11:00", e.TimeTo)
	assert.Equal(t, "Added "+e.ID[:8]+"  10:00-11:00  meeting  Sprint planning\n", got)
}

func TestBotShowsTheStatus(t *testing.T) {
	f, _ := startBot(t, "")
	reply(t, f, "/add Support QA")

	got := reply(t, f, "/status")

	assert.Contains(t, got, "Events today:       1\n")
	assert.Contains(t, got, "Next scheduled run: not scheduled\n")
}

func TestBotShowsTodaysSection(t *testing.T) {
	f, _ := startBot(t, "[log_repo]\npath = '"+t.TempDir()+"'\nremote = 'git@git.example.com:you/log.git'\n")
	reply(t, f, "/add Review backlog")

	got := reply(t, f, "/today")

	assert.Regexp(t, `^## \w+ - \w{3}_\d{2}\n\n- Review backlog\n$`, got)
}

func TestBotShowsTheWeeksFile(t *testing.T) {
	dir := t.TempDir()
	f, _ := startBot(t, "[log_repo]\npath = '"+dir+"'\nremote = 'git@git.example.com:you/log.git'\n")
	assert.Equal(t, "No report for this week yet.", reply(t, f, "/week"))
	name, err := report.RenderFilename(report.WeeklyDaysFilename, time.Now().In(jakarta))
	require.NoError(t, err)
	path := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("# Weekly Activity Log\n\n## Monday\n\n- standup\n"), 0o600))

	got := reply(t, f, "/week")

	assert.Equal(t, "# Weekly Activity Log\n\n## Monday\n\n- standup\n", got)
}
