package schtasks

import "time"

// name names the scheduled task.
const name = "devtrack-daily"

// Task schedules the daily run with a Windows scheduled task.
type Task struct {
	Local *time.Location // the zone Task Scheduler runs in; nil means time.Local
}
