package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// validateDoc parses version = 1 plus extra and returns the problems.
func validateDoc(t *testing.T, extra string) []Problem {
	t.Helper()
	_, err := Parse("config", []byte("version = 1\n"+extra))
	if err == nil {
		return nil
	}
	return problemsOf(t, err)
}

func TestValidateAcceptsGoodValues(t *testing.T) {
	doc := `timezone = "America/New_York"
identities = ["a@example.com"]
[collect]
roots = ["~/code"]
[collect.redaction]
patterns = ['\d+']
[schedule]
days = ["sat", "sun"]
time = "08:30"
wait_deadline = ""
[report]
format = "/srv/format"
filename = "{{.Date}}.md"
[pipeline]
mode = "remote"
[pipeline.remote]
webhook = "https://n8n.example.com/hook"
secret = "env:HOOK"
trigger = "push"
drive_format = "pdf"
[archive]
grace = "0d"
include = []
[log_repo]
path = "~/worklog"
`
	assert.Empty(t, validateDoc(t, doc))
}

func TestValidateReportsBadValues(t *testing.T) {
	tests := map[string]struct {
		doc  string
		key  string
		want string
	}{
		"empty root":         {doc: "[collect]\nroots = [\"\"]\n", key: "collect.roots[0]", want: "empty path"},
		"deadline too early": {doc: "[schedule]\nwait_deadline = \"16:00\"\n", key: "schedule.wait_deadline", want: "must be later than schedule.time (17:00)"},
		"bad deadline":       {doc: "[schedule]\nwait_deadline = \"late\"\n", key: "schedule.wait_deadline", want: `"late" is not a time; use HH:MM, such as "19:00"`},
		"empty format":       {doc: "[report]\nformat = \"\"\n", key: "report.format", want: "empty; use weekly-days, daily or a template directory"},
		"empty prompt":       {doc: "[report]\nprompt = \"\"\n", key: "report.prompt", want: `empty; use "default" or a prompt file`},
		"bad filename":       {doc: "[report]\nfilename = \"{{.Nope}}\"\n", key: "report.filename"},
		"bad mode":           {doc: "[pipeline]\nmode = \"cloud\"\n", key: "pipeline.mode", want: `"cloud" is not a mode; use local or remote`},
		"bad webhook":        {doc: "[pipeline.remote]\nwebhook = \"n8n\"\n", key: "pipeline.remote.webhook", want: `"n8n" is not an http or https URL`},
		"bad trigger":        {doc: "[pipeline.remote]\ntrigger = \"cron\"\n", key: "pipeline.remote.trigger", want: `"cron" is not a trigger; use webhook or push`},
		"empty trigger":      {doc: "[pipeline.remote]\ntrigger = \"\"\n", key: "pipeline.remote.trigger", want: `"" is not a trigger; use webhook or push`},
		"bad drive format":   {doc: "[pipeline.remote]\ndrive_format = \"word\"\n", key: "pipeline.remote.drive_format", want: `"word" is not a Drive format; use docx, pdf, odt, rtf, html, txt, gdoc or md`},
		"bad secret ref":     {doc: "[pipeline.remote]\nsecret = \"env:A-B\"\n", key: "pipeline.remote.secret", want: `"A-B" is not a valid environment variable name`},
		"bad archive name":   {doc: "[archive]\nname = \"{{\"\n", key: "archive.name"},
		"relative log repo":  {doc: "[log_repo]\npath = \"worklog\"\n", key: "log_repo.path", want: `"worklog" is relative; use an absolute path or one starting with ~/`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ps := validateDoc(t, tt.doc)
			if assert.Len(t, ps, 1) {
				assert.Equal(t, tt.key, ps[0].Key)
				if tt.want != "" {
					assert.Equal(t, tt.want, ps[0].Message)
				}
			}
		})
	}
}

func TestValidateRequiresVersion(t *testing.T) {
	_, err := Parse("config", []byte("timezone = \"UTC\"\n"))
	assert.Equal(t, []Problem{{Key: "version", Message: "missing; add version = 1"}}, problemsOf(t, err))
}

func TestValidateRefusesANewerVersion(t *testing.T) {
	_, err := Parse("config", []byte("version = 2\n"))
	assert.Equal(t, []Problem{{Key: "version", Line: 1,
		Message: "config version 2 is newer than this devtrack reads (1); update devtrack"}}, problemsOf(t, err))
}

func TestCheckURL(t *testing.T) {
	assert.NoError(t, checkURL("http://localhost:11434"))
	assert.NoError(t, checkURL("https://example.com/x"))
	assert.Error(t, checkURL("https://"))
	assert.Error(t, checkURL("example.com"))
	assert.EqualError(t, checkURL("ftp://u:pw@example.com"), `"ftp://u:********@example.com" is not an http or https URL`)
}

func TestValidateAcceptsDiffSettings(t *testing.T) {
	doc := `[diffs]
mode = "stats"
max_lines = 200
exclude = ["internal/billing/**", "*.sql"]
strict = true
[[diffs.override]]
path = "~/oss/**"
mode = "lines"
[[diffs.override]]
host = "gitlab.example.com"
mode = "off"
`
	assert.Empty(t, validateDoc(t, doc))
}

func TestValidateReportsBadDiffSettings(t *testing.T) {
	notMode := func(m string) string { return `"` + m + `" is not a mode; use off, stats or lines` }
	tests := map[string]struct {
		doc  string
		key  string
		want string
	}{
		"bad mode":          {doc: "[diffs]\nmode = \"full\"\n", key: "diffs.mode", want: notMode("full")},
		"no lines":          {doc: "[diffs]\nmax_lines = 0\n", key: "diffs.max_lines", want: "must be 1 or more"},
		"bad exclude":       {doc: "[diffs]\nexclude = [\"[a\"]\n", key: "diffs.exclude[0]", want: `"[a" is not a glob pattern`},
		"empty exclude":     {doc: "[diffs]\nexclude = [\"\"]\n", key: "diffs.exclude[0]", want: "empty pattern"},
		"override bad mode": {doc: "[[diffs.override]]\nhost = \"example.com\"\nmode = \"all\"\n", key: "diffs.override[0].mode", want: notMode("all")},
		"override no mode":  {doc: "[[diffs.override]]\nhost = \"example.com\"\n", key: "diffs.override[0].mode", want: notMode("")},
		"override no match": {doc: "[[diffs.override]]\nmode = \"off\"\n", key: "diffs.override[0]", want: "set path or host"},
		"override both": {doc: "[[diffs.override]]\npath = \"~/x\"\nhost = \"example.com\"\nmode = \"off\"\n",
			key: "diffs.override[0]", want: "set path or host, not both"},
		"override bad glob": {doc: "[[diffs.override]]\npath = \"~/[x\"\nmode = \"off\"\n", key: "diffs.override[0].path", want: `"~/[x" is not a glob pattern`},
		"override URL as host": {doc: "[[diffs.override]]\nhost = \"https://example.com\"\nmode = \"off\"\n",
			key: "diffs.override[0].host", want: `"https://example.com" is not a host name; use one such as "gitlab.example.com"`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ps := validateDoc(t, tt.doc)
			if assert.Len(t, ps, 1) {
				assert.Equal(t, tt.key, ps[0].Key)
				assert.Equal(t, tt.want, ps[0].Message)
			}
		})
	}
}

func TestDefaultTurnsDiffsOff(t *testing.T) {
	d := Default().Diffs
	assert.Equal(t, DiffsOff, d.Mode)
	assert.Equal(t, 400, d.MaxLines)
	assert.False(t, d.Strict)
}
