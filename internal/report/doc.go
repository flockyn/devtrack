// Package report renders and merges report sections from templates.
//
// # Weeks and file names
//
// Weeks are ISO 8601 weeks: they start on Monday and belong to the year that
// holds their Thursday, so Mon 29 Dec 2025 is in 2026-W01 and Sun 03 Jan 2021
// is still in 2020-W53. [RenderFilename] renders a text/template pattern with
// a [Period], whose fields are all strings:
//
//	.ISOYear   ISO week-year, 4 digits        2026
//	.ISOWeek   ISO week, 2 digits             01
//	.Monday    week's Monday, "Jan_02"        Dec_29
//	.Friday    week's Friday, "Jan_02"        Jan_02
//	.Date      the date, "2006-01-02"         2025-12-29
//	.Year      calendar year of the date      2025
//	.Weekday   weekday name of the date       Monday
//
// The default weekly-days name,
// "logs/{{.ISOYear}}/{{.ISOYear}}_W{{.ISOWeek}}_{{.Monday}}-{{.Friday}}.md",
// gives "logs/2026/2026_W01_Dec_29-Jan_02.md". Use .ISOYear, not .Year, next
// to .ISOWeek: the calendar year is wrong for weeks that cross a new year.
//
// # Formats
//
// A format is a directory with two text/template files: file.md.tmpl renders
// a new report file from a [Period], and day.md.tmpl renders one day's section
// from a [DayView]. The built-in formats are weekly-days (one file per ISO
// week, one "## Friday - Dec_05" section per day) and daily (one file per
// day). [LoadFormat] reads each template from an override directory first,
// so a log repo can replace either file.
//
// A day template must start with the day's heading, "## {{.Heading}}": the
// heading text is how [ReplaceSection] finds the section again.
//
// # Sections
//
// [ReplaceSection] parses the report with goldmark and replaces only the
// day's section, from its heading to the next heading of the same or a higher
// level. A missing day is inserted in date order. Everything outside the
// section, including hand-written text and headings inside code blocks, is
// kept byte for byte.
package report
