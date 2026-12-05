package systemd

import (
	"bytes"
	"embed"
	"fmt"
	"strings"
	"text/template"
	"time"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

//go:embed daily.service.tmpl daily.timer.tmpl bot.service.tmpl
var templates embed.FS

var units = template.Must(template.ParseFS(templates, "*.tmpl"))

// Units returns the service and timer units for s.
func Units(s scheduler.Schedule) (service, timer []byte, err error) {
	calendar, err := onCalendar(s)
	if err != nil {
		return nil, nil, err
	}
	data := struct{ Binary, OnCalendar string }{execQuote(s.Binary), calendar}
	if service, err = render("daily.service.tmpl", data); err != nil {
		return nil, nil, err
	}
	if timer, err = render("daily.timer.tmpl", data); err != nil {
		return nil, nil, err
	}
	return service, timer, nil
}

func render(name string, data any) ([]byte, error) {
	var b bytes.Buffer
	if err := units.ExecuteTemplate(&b, name, data); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	return b.Bytes(), nil
}

// onCalendar returns the OnCalendar expression for s, in its time zone
// unless that is the system's.
func onCalendar(s scheduler.Schedule) (string, error) {
	hour, minute, err := s.Clock()
	if err != nil {
		return "", err
	}
	days := make([]string, len(s.Days))
	for i, d := range s.Days {
		days[i] = strings.ToUpper(d[:1]) + d[1:]
	}
	expr := fmt.Sprintf("%s *-*-* %02d:%02d:00", strings.Join(days, ","), hour, minute)
	if s.Location != nil && s.Location != time.Local {
		expr += " " + s.Location.String()
	}
	return expr, nil
}

// execQuote quotes path as one ExecStart word, escaping specifiers and variables.
func execQuote(path string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`).Replace(path) + `"`
}
