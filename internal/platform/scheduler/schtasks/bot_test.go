package schtasks

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/test/fixtures"
	mocks "github.com/flockyn/devtrack/test/mocks/scheduler"
)

func newBot(t *testing.T) (Bot, *mocks.MockRunner) {
	t.Helper()
	run := mocks.NewMockRunner(t)
	return Bot{Dir: filepath.Join(t.TempDir(), "state"), User: `PC\you`, Run: run}, run
}

func TestBotDefinitionStartsTheBotAtLogonAndRestartsIt(t *testing.T) {
	b := Bot{User: `PC\you`}
	fixtures.AssertScheduler(t, "schtasks/devtrack-bot.golden.xml", b.Definition(`C:\Users\you\My Apps\devtrack.exe`))
}

func TestBotInstallCreatesTheTaskAndStartsIt(t *testing.T) {
	b, run := newBot(t)
	path := filepath.Join(b.Dir, "devtrack-bot.xml")
	var written string
	create := run.EXPECT().Run(mock.Anything, schtasks("/Create", "/XML", path, "/TN", "devtrack-bot", "/F")).
		Run(func(context.Context, scheduler.Command) { written = readUTF16(t, path) }).Return("", nil).Once()
	start := run.EXPECT().Run(mock.Anything, schtasks("/Run", "/TN", "devtrack-bot")).Return("", nil).Once()
	mock.InOrder(create, start)

	require.NoError(t, b.Install(context.Background(), `C:\devtrack.exe`))

	assert.Equal(t, string(b.Definition(`C:\devtrack.exe`)), written)
	assert.NoFileExists(t, path)
}

func TestBotRemoveStopsAndDeletesAnInstalledTask(t *testing.T) {
	b, run := newBot(t)
	listing := run.EXPECT().Run(mock.Anything, list).Return("\"\\devtrack-bot\",\"N/A\",\"Running\"\r\n", nil).Once()
	end := run.EXPECT().Run(mock.Anything, schtasks("/End", "/TN", "devtrack-bot")).Return("", nil).Once()
	del := run.EXPECT().Run(mock.Anything, schtasks("/Delete", "/TN", "devtrack-bot", "/F")).Return("", nil).Once()
	mock.InOrder(listing, end, del)

	assert.NoError(t, b.Remove(context.Background()))
}

func TestBotRemoveSkipsAMissingTask(t *testing.T) {
	b, run := newBot(t)
	run.EXPECT().Run(mock.Anything, list).Return(listed, nil).Once()
	assert.NoError(t, b.Remove(context.Background()))
}

func TestBotIsAService(t *testing.T) {
	var s scheduler.Service = Bot{}
	assert.Equal(t, "the scheduled task devtrack-bot", s.Name())
}
