package report

import "time"

// Week is an ISO 8601 week: weeks start on Monday and belong to the year
// that holds their Thursday, so Mon 29 Dec 2025 starts 2026-W01.
type Week struct {
	Year   int       // ISO week-year, not always the calendar year
	Number int       // 1 to 53
	Monday time.Time // midnight on the week's Monday, in the date's location
}

// WeekOf returns the ISO week that holds the date.
func WeekOf(date time.Time) Week {
	year, number := date.ISOWeek()
	day := startOfDay(date)
	offset := (int(day.Weekday()) + 6) % 7 // days since Monday
	return Week{Year: year, Number: number, Monday: day.AddDate(0, 0, -offset)}
}

// Day returns the week's day at offset days after Monday (0 = Monday).
func (w Week) Day(offset int) time.Time {
	return w.Monday.AddDate(0, 0, offset)
}

// Friday returns midnight on the week's Friday.
func (w Week) Friday() time.Time {
	return w.Day(4)
}

// Sunday returns midnight on the week's Sunday, its last day.
func (w Week) Sunday() time.Time {
	return w.Day(6)
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}
