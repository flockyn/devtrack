package archive

import "time"

// Due reports whether the archive of year is due at now: grace after the end
// of the year's last ISO week, in now's zone.
func Due(year int, now time.Time, grace time.Duration) bool {
	return !now.Before(weekEnd(year, now.Location()).Add(grace))
}

// weekEnd returns the start of the Monday after the last ISO week of year,
// the week that holds 28 December.
func weekEnd(year int, loc *time.Location) time.Time {
	dec28 := time.Date(year, time.December, 28, 0, 0, 0, 0, loc)
	sinceMonday := (int(dec28.Weekday()) + 6) % 7
	return dec28.AddDate(0, 0, 7-sinceMonday)
}
