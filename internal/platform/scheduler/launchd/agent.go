package launchd

import (
	"time"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// label names the agent; the plist file is label + ".plist".
const label = "com.github.flockyn.devtrack.daily"

// Agent schedules the daily run with a launchd user agent.
type Agent struct {
	Dir   string           // the LaunchAgents directory, such as ~/Library/LaunchAgents
	Logs  string           // where the run's output goes, the state directory
	UID   int              // the user whose gui domain loads the agent
	Local *time.Location   // the zone launchd runs in; nil means time.Local
	Run   scheduler.Runner // runs launchctl
}
