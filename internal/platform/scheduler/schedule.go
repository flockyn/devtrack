package scheduler

import (
	"fmt"
	"slices"
	"time"
)

// weekdays maps the configured day names to their weekdays.
var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

// Schedule is when the daily run happens and the binary it calls.
type Schedule struct {
	Days     []string       // mon … sun
	Time     string         // HH:MM in Location
	Location *time.Location // the configured time zone
	Binary   string         // absolute path of devtrack
}

// Weekdays returns the weekdays of s.Days, skipping unknown names.
func (s Schedule) Weekdays() []time.Weekday {
	var days []time.Weekday
	for _, d := range s.Days {
		if wd, ok := weekdays[d]; ok {
			days = append(days, wd)
		}
	}
	return days
}

// Clock returns the hour and minute of s.Time.
func (s Schedule) Clock() (hour, minute int, err error) {
	t, err := time.Parse("15:04", s.Time)
	if err != nil {
		return 0, 0, fmt.Errorf("schedule time %q is not HH:MM", s.Time)
	}
	return t.Hour(), t.Minute(), nil
}

// Next returns the first run strictly after now.
func (s Schedule) Next(now time.Time) (time.Time, error) {
	hour, minute, err := s.Clock()
	if err != nil {
		return time.Time{}, err
	}
	days := s.Weekdays()
	local := now.In(s.Location)
	for i := range 8 {
		run := time.Date(local.Year(), local.Month(), local.Day()+i, hour, minute, 0, 0, s.Location)
		if slices.Contains(days, run.Weekday()) && run.After(now) {
			return run, nil
		}
	}
	return time.Time{}, fmt.Errorf("schedule has no valid day in %v", s.Days)
}

// In returns the sorted weekdays and today's run time of s moved to loc, or to
// time.Local when loc is nil; the days shift when midnight is crossed.
func (s Schedule) In(loc *time.Location) ([]time.Weekday, time.Time, error) {
	if loc == nil {
		loc = time.Local
	}
	hour, minute, err := s.Clock()
	if err != nil {
		return nil, time.Time{}, err
	}
	today := time.Now().In(s.Location)
	at := time.Date(today.Year(), today.Month(), today.Day(), hour, minute, 0, 0, s.Location)
	moved := at.In(loc)
	shift := int(dateOf(moved).Sub(dateOf(at)).Hours() / 24)
	var days []time.Weekday
	for _, d := range s.Weekdays() {
		days = append(days, (d+time.Weekday(shift)+7)%7)
	}
	slices.Sort(days)
	return days, moved, nil
}

// dateOf returns t's calendar date as midnight UTC.
func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
