package report

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"text/template"
	"time"
)

// Built-in format names.
const (
	FormatWeeklyDays = "weekly-days"
	FormatDaily      = "daily"
)

// Template file names inside a format's directory.
const (
	FileTemplate = "file.md.tmpl" // renders a new report file from a Period
	DayTemplate  = "day.md.tmpl"  // renders one day's section from a DayView
)

//go:embed templates
var embedded embed.FS

// ErrUnknownFormat is returned when neither the override directory nor the
// built-in templates have a format's template.
var ErrUnknownFormat = errors.New("report: unknown format")

// Format renders report files and day sections.
type Format struct {
	Name     string
	Filename string // default filename pattern; empty for custom formats
	file     *template.Template
	day      *template.Template
}

// LoadFormat loads the templates of the named format. Each template is read
// from override at "<name>/file.md.tmpl" and "<name>/day.md.tmpl" when present
// (override may be nil), else from the built-in templates. A custom name works
// when override has both templates.
func LoadFormat(name string, override fs.FS) (*Format, error) {
	if name == "" || !fs.ValidPath(name) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, name)
	}
	file, err := loadTemplate(name, FileTemplate, override)
	if err != nil {
		return nil, err
	}
	day, err := loadTemplate(name, DayTemplate, override)
	if err != nil {
		return nil, err
	}
	f := &Format{Name: name, file: file, day: day}
	switch name {
	case FormatWeeklyDays:
		f.Filename = WeeklyDaysFilename
	case FormatDaily:
		f.Filename = DailyFilename
	}
	return f, nil
}

func loadTemplate(name, file string, override fs.FS) (*template.Template, error) {
	path := name + "/" + file
	src, err := readOverride(override, path)
	if errors.Is(err, fs.ErrNotExist) {
		src, err = fs.ReadFile(embedded, "templates/"+path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %q has no %s", ErrUnknownFormat, name, file)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("report: read template %s: %w", path, err)
	}
	tmpl, err := template.New(path).Option("missingkey=error").Parse(string(src))
	if err != nil {
		return nil, fmt.Errorf("report: parse template %s: %w", path, err)
	}
	return tmpl, nil
}

func readOverride(override fs.FS, path string) ([]byte, error) {
	if override == nil {
		return nil, fs.ErrNotExist
	}
	return fs.ReadFile(override, path)
}

// RenderFile renders a new report file for the period holding date.
func (f *Format) RenderFile(date time.Time) ([]byte, error) {
	return execute(f.file, PeriodOf(date))
}

// RenderDay renders the day's section, starting with its heading.
func (f *Format) RenderDay(day Day) ([]byte, error) {
	return execute(f.day, day.View())
}

// execute renders tmpl and ends the output with exactly one newline, so
// templates need not manage trailing blank lines.
func execute(tmpl *template.Template, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("report: render %s: %w", tmpl.Name(), err)
	}
	out := bytes.TrimRight(buf.Bytes(), "\r\n")
	return append(out, '\n'), nil
}
