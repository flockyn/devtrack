package launchd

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

//go:embed daily.plist.tmpl
var source string

var plist = template.Must(template.New("daily.plist").Funcs(template.FuncMap{"xml": xmlEscape}).Parse(source))

// Plist returns the agent's property list for s, its days and time moved to
// the zone launchd runs in.
func (a Agent) Plist(s scheduler.Schedule) ([]byte, error) {
	local := a.Local
	if local == nil {
		local = time.Local
	}
	days, at, err := s.In(local)
	if err != nil {
		return nil, err
	}
	data := struct {
		Label, Binary, Logs string
		Days                []time.Weekday
		At                  time.Time
	}{label, s.Binary, a.Logs, days, at}
	var b bytes.Buffer
	if err := plist.Execute(&b, data); err != nil {
		return nil, fmt.Errorf("render %s.plist: %w", label, err)
	}
	return b.Bytes(), nil
}

// xmlEscape escapes s as XML character data.
func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
