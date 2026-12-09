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
// The built-in day templates write a stand-up update: "**✅ Done**" with one
// item per task, meeting and work entry from [DayView.Done], each
// "- **title** · meta" with its sub-bullets, the meta being the project, the
// status, the request links and the time joined by " · "; then
// "**🚧 Blockers**" and "**➡️ Next**" with their bullets, each label only when
// it has any. A day with nothing keeps just its heading.
//
// # Sections
//
// [ReplaceSection] parses the report with goldmark and replaces only the
// day's section, from its heading to the next heading of the same or a higher
// level. A missing day is inserted in date order. Everything outside the
// section, including hand-written text and headings inside code blocks, is
// kept byte for byte.
//
// # Merging
//
// [Merger] merges a day into its existing section with an LLM. The day's data
// rendered by the day template is the plain list; the LLM gets the prompt
// (the built-in templates/prompt.md, or a file from [LoadPrompt]) as system
// prompt, and the current section and the plain list as user prompt. When
// the day has records of its commit changes (see package diffs), the user
// prompt gives them first, after a label saying they are context for
// describing the work and never to be quoted, one record per line as the
// push writes it. The plain list never shows them.
//
// [Validate] checks the answer: it must start with the day's heading, keep
// every hand-written line (a line of the current section that is not in the
// plain list and holds none of its URLs, compared without list marker and
// extra spaces), keep every URL of the plain list and add no URL that is in
// neither section. It must use no heading or label but Done, Blockers and
// Next, unless the plain list has it or the current section has it by hand,
// add Blockers only when the plain list or the current section has blockers,
// and keep the meta line of each Done item of the plain list, word for word,
// after an item's title. A hand-written line stays under its parent, the
// nearest less indented line above it, when the answer has that parent, and
// is not indented without one. A hand-written line whose parent is gone
// becomes a top-level bullet at the top of the section before the prompt sees
// it. With commit changes, the merge also rejects an answer that holds one of
// their changed lines of 20 characters or more, without its surrounding
// space, or one of their file paths that has a folder or an extension, with
// no path character before it and none but a full stop after it.
//
// A day is merged again on each run. [Merged.Generated] holds the lines a
// merge wrote itself: its section without the hand-written lines it kept.
// Given them back in [Current], the next merge of the day drops those of its
// current section that the data no longer has before the prompt, the checks
// and the fallback see it, so a branch that got a request is not listed
// twice. A Done item whose meta changed, such as its time or status, is
// replaced by the plain list's item with the same "- **title**", so the
// hand-written lines under it keep their parent. A line the user added or
// edited in between is not among them and is kept. A rejected answer is asked
// for once more with the problems appended; a second rejection, an LLM error
// or no LLM at all gives [Fallback]: the plain list with each hand-written
// line under its parent, after the sibling it followed or else last, and the
// other hand-written lines first. The fallback passes validation and is
// stable when run again.
//
// # Settings
//
// [Merger.Settings] lists what another machine needs to make the same
// report, by path: the format's two templates under its name, the prompt as
// prompt.md, and report.toml with the format name, the filename pattern,
// the language when one is set, and drive, the format of n8n's Drive copy,
// when one is set. The daily run publishes them to the log repo's
// .devtrack/ directory. Local runs read their own config, not
// .devtrack/.
package report
