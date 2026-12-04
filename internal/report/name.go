package report

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"text/template"
	"time"
)

// Date layouts used in file names, titles and day headings. ShortDateLayout
// gives "Dec_05": underscores keep file names free of spaces and still read
// well in headings.
const (
	ShortDateLayout = "Jan_02"
	ISODateLayout   = "2006-01-02"
)

// Default filename patterns for the built-in formats. Both put a date's file
// under its ISO week-year, so a year's logs match its ISO weeks.
const (
	WeeklyDaysFilename = "logs/{{.ISOYear}}/{{.ISOYear}}_W{{.ISOWeek}}_{{.Monday}}-{{.Friday}}.md"
	DailyFilename      = "logs/{{.ISOYear}}/{{.Date}}.md"
)

// Period holds the values a filename pattern or file template can use for one
// date. Every field is a string so patterns need no formatting functions.
type Period struct {
	ISOYear  string   // ISO week-year, 4 digits: "2026" for Mon 29 Dec 2025
	ISOWeek  string   // ISO week, 2 digits: "01" to "53"
	Monday   string   // the week's Monday as ShortDateLayout: "Dec_29"
	Friday   string   // the week's Friday as ShortDateLayout: "Jan_02"
	Date     string   // the date as ISODateLayout: "2025-12-29"
	Year     string   // calendar year of the date, 4 digits: "2025"
	Weekday  string   // English weekday name of the date: "Monday"
	Heading  string   // the date's day heading text: "Monday - Dec_29"
	Weekdays []string // day heading texts for Monday to Friday of the week
}

// PeriodOf returns the Period for a date.
func PeriodOf(date time.Time) Period {
	w := WeekOf(date)
	weekdays := make([]string, 5)
	for i := range weekdays {
		weekdays[i] = DayHeading(w.Day(i))
	}
	return Period{
		ISOYear:  fmt.Sprintf("%04d", w.Year),
		ISOWeek:  fmt.Sprintf("%02d", w.Number),
		Monday:   w.Monday.Format(ShortDateLayout),
		Friday:   w.Friday().Format(ShortDateLayout),
		Date:     date.Format(ISODateLayout),
		Year:     strconv.Itoa(date.Year()),
		Weekday:  date.Weekday().String(),
		Heading:  DayHeading(date),
		Weekdays: weekdays,
	}
}

// DayHeading returns the text of a day's section heading, "Friday - Dec_05".
func DayHeading(date time.Time) string {
	return date.Weekday().String() + " - " + date.Format(ShortDateLayout)
}

// ErrInvalidFilename is returned when a rendered filename is not a clean,
// relative, slash-separated path.
var ErrInvalidFilename = errors.New("report: invalid filename")

// RenderFilename renders a text/template filename pattern, such as
// "logs/{{.ISOYear}}/{{.ISOYear}}_W{{.ISOWeek}}_{{.Monday}}-{{.Friday}}.md",
// with the Period of date. The result is relative to the log repo and uses
// forward slashes on every OS.
func RenderFilename(pattern string, date time.Time) (string, error) {
	tmpl, err := template.New("filename").Option("missingkey=error").Parse(pattern)
	if err != nil {
		return "", fmt.Errorf("report: parse filename %q: %w", pattern, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, PeriodOf(date)); err != nil {
		return "", fmt.Errorf("report: render filename %q: %w", pattern, err)
	}
	name := buf.String()
	if name == "." || !fs.ValidPath(name) {
		return "", fmt.Errorf("%w: %q", ErrInvalidFilename, name)
	}
	return name, nil
}
