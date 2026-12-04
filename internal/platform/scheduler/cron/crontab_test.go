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

func TestInstallMovesTheTimeToTheSystemZone(t *testing.T) {
	tests := []struct {
		name, time string
		days       []string
		want       string
	}{
		{"same day", "17:00", []string{"mon", "fri"}, "0 10 * * 1,5 "},
		{"previous day", "05:30", []string{"mon", "fri"}, "30 22 * * 0,4 "},
		{"wraps the week", "05:30", []string{"sun"}, "30 22 * * 6 "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := mocks.NewMockRunner(t)
			c := Crontab{Run: run, Local: time.UTC}
			s := weekdays()
			s.Days, s.Time, s.Binary = tt.days, tt.time, "/opt/100%/devtrack"
			run.EXPECT().Run(mock.Anything, list).Return("", nil).Once()
			run.EXPECT().Run(mock.Anything, write(tt.want+`'/opt/100\%/devtrack' daily # devtrack:daily`+"\n")).
				Return("", nil).Once()
			require.NoError(t, c.Install(context.Background(), s))
		})
	}
}

func TestRemoveDeletesOnlyItsOwnLine(t *testing.T) {
	c, run := newCrontab(t)
	run.EXPECT().Run(mock.Anything, list).Return(other+entry, nil).Once()
	run.EXPECT().Run(mock.Anything, write(other)).Return("", nil).Once()
	require.NoError(t, c.Remove(context.Background()))
}

func TestRemoveLeavesACrontabWithoutItsLineAlone(t *testing.T) {
	c, run := newCrontab(t)
	run.EXPECT().Run(mock.Anything, list).Return(other, nil).Once()
	require.NoError(t, c.Remove(context.Background()))
}

func TestInstalledLooksForItsOwnLine(t *testing.T) {
	c, run := newCrontab(t)
	run.EXPECT().Run(mock.Anything, list).Return(other, nil).Once()
	run.EXPECT().Run(mock.Anything, list).Return(other+entry, nil).Once()

	installed, err := c.Installed(context.Background())
	require.NoError(t, err)
	assert.False(t, installed)
	installed, err = c.Installed(context.Background())
	require.NoError(t, err)
	assert.True(t, installed)
}

func TestCrontabIsAScheduler(t *testing.T) {
	var s scheduler.Scheduler = Crontab{}
	assert.Equal(t, "the user's crontab", s.Name())
}
