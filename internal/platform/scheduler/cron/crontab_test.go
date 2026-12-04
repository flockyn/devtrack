package cron

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	mocks "github.com/flockyn/devtrack/test/mocks/scheduler"
)

var (
	list  = scheduler.Command{Name: "crontab", Args: []string{"-l"}}
	utc7  = time.FixedZone("UTC+7", 7*3600)
	other = "MAILTO=you@example.com\n# nightly backup\n30 2 * * * /usr/local/bin/backup\n"
)

func write(content string) scheduler.Command {
	return scheduler.Command{Name: "crontab", Args: []string{"-"}, Stdin: content}
}

func weekdays() scheduler.Schedule {
	return scheduler.Schedule{
		Days:     []string{"mon", "tue", "wed", "thu", "fri"},
		Time:     "17:00",
		Location: utc7,
		Binary:   "/home/you/My Apps/devtrack",
	}
}

func newCrontab(t *testing.T) (Crontab, *mocks.MockRunner) {
	t.Helper()
	run := mocks.NewMockRunner(t)
	return Crontab{Run: run, Local: utc7}, run
}

const entry = "0 17 * * 1,2,3,4,5 '/home/you/My Apps/devtrack' daily # devtrack:daily\n"

func TestInstallAddsItsLineAndKeepsTheOthers(t *testing.T) {
	c, run := newCrontab(t)
	run.EXPECT().Run(mock.Anything, list).Return(other, nil).Once()
	run.EXPECT().Run(mock.Anything, write(other+entry)).Return("", nil).Once()
	require.NoError(t, c.Install(context.Background(), weekdays()))
}

func TestInstallReplacesItsOwnLine(t *testing.T) {
	c, run := newCrontab(t)
	old := "0 9 * * 1 '/old/devtrack' daily # devtrack:daily\n"
	run.EXPECT().Run(mock.Anything, list).Return("# first\n"+old+"30 2 * * * backup", nil).Once()
	run.EXPECT().Run(mock.Anything, write("# first\n30 2 * * * backup\n"+entry)).Return("", nil).Once()
	require.NoError(t, c.Install(context.Background(), weekdays()))
}

func TestInstallStartsACrontab(t *testing.T) {
	c, run := newCrontab(t)
	run.EXPECT().Run(mock.Anything, list).Return("", errors.New("crontab -l: exit status 1: no crontab for you")).Once()
	run.EXPECT().Run(mock.Anything, write(entry)).Return("", nil).Once()
	require.NoError(t, c.Install(context.Background(), weekdays()))
}

func TestInstallLeavesAnUnreadableCrontabAlone(t *testing.T) {
	c, run := newCrontab(t)
	run.EXPECT().Run(mock.Anything, list).Return("", assert.AnError).Once()
	assert.ErrorIs(t, c.Install(context.Background(), weekdays()), assert.AnError)
}
