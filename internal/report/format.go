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
	FileTemplate = "file.md.tmpl"
	DayTemplate  = "day.md.tmpl"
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
	sources  map[string][]byte // template sources by file name
}

// LoadFormat loads the named format, reading each template from
// "<name>/<template>" in override (which may be nil) before the built-in ones.
// It returns ErrUnknownFormat when a template is found in neither.
func LoadFormat(name string, override fs.FS) (*Format, error) {
	if name == "" || !fs.ValidPath(name) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, name)
	}
	f := &Format{Name: name, sources: map[string][]byte{}}
	var err error
	if f.file, err = f.loadTemplate(FileTemplate, override); err != nil {
		return nil, err
	}
	if f.day, err = f.loadTemplate(DayTemplate, override); err != nil {
		return nil, err
	}
	switch name {
	case FormatWeeklyDays:
		f.Filename = WeeklyDaysFilename
	case FormatDaily:
		f.Filename = DailyFilename
	}
	return f, nil
}

func (f *Format) loadTemplate(file string, override fs.FS) (*template.Template, error) {
	name := f.Name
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
	f.sources[file] = src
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

// execute renders tmpl and ends the output with exactly one newline.
func execute(tmpl *template.Template, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("report: render %s: %w", tmpl.Name(), err)
	}
	out := bytes.TrimRight(buf.Bytes(), "\r\n")
	return append(out, '\n'), nil
}
