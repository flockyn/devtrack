package cli

import (
	"context"
	"testing"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	mocks "github.com/flockyn/devtrack/test/mocks/scheduler"
)

// noScheduler keeps tests away from the real systemd and crontab.
func noScheduler(context.Context) (scheduler.Scheduler, error) {
	return nil, scheduler.ErrUnsupported
}

// useScheduler makes the commands use a mock scheduler named "the test scheduler".
func useScheduler(t *testing.T) *mocks.MockScheduler {
	t.Helper()
	s := mocks.NewMockScheduler(t)
	s.EXPECT().Name().Return("the test scheduler").Maybe()
	newScheduler = func(context.Context) (scheduler.Scheduler, error) { return s, nil }
	t.Cleanup(func() { newScheduler = noScheduler })
	return s
}
