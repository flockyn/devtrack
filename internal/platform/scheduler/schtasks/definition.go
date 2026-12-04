package schtasks

import (
	"bytes"
	_ "embed"
	"encoding/xml"
	"fmt"
	"strings"
	"text/template"
	"time"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

//go:embed daily.xml.tmpl
var source string

var definition = template.Must(template.New("daily.xml").Funcs(template.FuncMap{"xml": xmlEscape}).Parse(source))

// Definition returns the task's XML for s, its days and time moved to the zone
// Task Scheduler runs in, starting at the first run after now.
func (t Task) Definition(s scheduler.Schedule, now time.Time) ([]byte, error) {
	days, _, err := s.In(t.Local)
	if err != nil {
		return nil, err
	}
	next, err := s.Next(now)
	if err != nil {
		return nil, err
	}
	data := struct {
		Binary string
		Days   []time.Weekday
		Start  time.Time
	}{s.Binary, days, next.In(t.local())}
	var b bytes.Buffer
	if err := definition.Execute(&b, data); err != nil {
		return nil, fmt.Errorf("render %s.xml: %w", name, err)
	}
	return b.Bytes(), nil
}

func (t Task) local() *time.Location {
	if t.Local == nil {
		return time.Local
	}
	return t.Local
}

// xmlEscape escapes s as XML character data.
func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
