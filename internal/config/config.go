package config

import (
	"time"
	_ "time/tzdata" // time zones work on systems without a zoneinfo database

	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/report"
)

// Version is the config format version this build reads.
const Version = 1

// Pipeline modes.
const (
	ModeLocal  = "local"
	ModeRemote = "remote"
)

// Remote mode triggers: what starts the report after the push.
const (
	TriggerWebhook = "webhook" // devtrack daily calls the webhook
	TriggerPush    = "push"    // the log repo's host calls n8n on the push
)

// DriveDocx is the default format of the Drive copy n8n makes in remote mode.
const DriveDocx = "docx"

// DriveFormats are the formats of the Drive copy: files Google exports, the
// Google Doc itself (gdoc) or the report file as it is (md).
var DriveFormats = []string{DriveDocx, "pdf", "odt", "rtf", "html", "txt", "gdoc", "md"}

// Config is the whole config file.
type Config struct {
	Version    int       `toml:"version"`
	Timezone   string    `toml:"timezone"`
	Identities []string  `toml:"identities"`
	Collect    Collect   `toml:"collect"`
	Schedule   Schedule  `toml:"schedule"`
	LogRepo    LogRepo   `toml:"log_repo"`
	Hosts      []Section `toml:"hosts,omitempty"`
	LLM        Section   `toml:"llm,omitempty"`
	Report     Report    `toml:"report"`
	Pipeline   Pipeline  `toml:"pipeline"`
	Outputs    []Section `toml:"outputs,omitempty"`
	Archive    Archive   `toml:"archive"`
	Diffs      Diffs     `toml:"diffs"`

	file string
	pos  positions
}

// Collect selects the repositories and events to record.
type Collect struct {
	Roots     []string          `toml:"roots"`
	Exclude   []string          `toml:"exclude"`
	Aliases   map[string]string `toml:"aliases"` // repo path -> display name
	Redaction Redaction         `toml:"redaction"`
}

// Redaction masks matching text before it leaves the machine.
type Redaction struct {
	Enabled  bool     `toml:"enabled"`
	Patterns []string `toml:"patterns"` // regular expressions
}

// Schedule is when the daily run happens, in the configured time zone.
type Schedule struct {
	Days         []string `toml:"days"`          // mon … sun
	Time         string   `toml:"time"`          // HH:MM
	WaitDeadline string   `toml:"wait_deadline"` // HH:MM; stop waiting for an unreachable host
}

// LogRepo is the Git repository the report is written to.
type LogRepo struct {
	Path   string `toml:"path"`
	Remote string `toml:"remote"`
}

// Report selects the report format, prompt and file name.
type Report struct {
	Format   string `toml:"format"`   // weekly-days, daily or a template directory
	Prompt   string `toml:"prompt"`   // "default" or a prompt file
	Filename string `toml:"filename"` // text/template pattern
}

// Pipeline selects where the daily summary runs.
type Pipeline struct {
	Mode   string `toml:"mode"` // local or remote
	Remote Remote `toml:"remote"`
}

// Remote is the webhook that runs the summary in remote mode.
type Remote struct {
	Webhook string `toml:"webhook"`
	Secret  Secret `toml:"secret"`
	Trigger string `toml:"trigger"` // webhook or push

	DriveFormat string `toml:"drive_format"` // one of DriveFormats
}

// Archive controls the year-end archive.
type Archive struct {
	Enabled         bool     `toml:"enabled"`
	Grace           string   `toml:"grace"` // such as "7d" or "36h"
	Name            string   `toml:"name"`
	Include         []string `toml:"include"` // logs, events
	RemoveOriginals bool     `toml:"remove_originals"`
	SendToOutputs   bool     `toml:"send_to_outputs"`
	LocalRetention  int      `toml:"local_retention"` // days; 0 deletes pushed local events
}

// Diff modes: how much of each commit's changes is recorded for the report.
const (
	DiffsOff   = diffs.ModeOff   // nothing
	DiffsStats = diffs.ModeStats // the message body and each file's path and line counts
	DiffsLines = diffs.ModeLines // stats, plus the changed lines after the filters
)

// Diffs selects what is recorded of each commit's changes for the report.
type Diffs struct {
	Mode     string         `toml:"mode"`      // off, stats or lines
	MaxLines int            `toml:"max_lines"` // changed lines kept per commit; more falls back to stats
	Exclude  []string       `toml:"exclude"`   // path globs whose lines are never kept, besides the defaults
	Strict   bool           `toml:"strict"`    // drop a hunk with a secret instead of masking it
	Override []DiffOverride `toml:"override"`
}

// DiffOverride sets the diff mode of the repos in a folder or on a code host.
type DiffOverride struct {
	Path string `toml:"path"` // folder glob of repos
	Host string `toml:"host"` // code host of the repos' origin
	Mode string `toml:"mode"`
}

// Default returns a config with every default set and no plugins.
func Default() Config {
	return Config{
		Schedule: Schedule{
			Days:         []string{"mon", "tue", "wed", "thu", "fri"},
			Time:         "17:00",
			WaitDeadline: "19:00",
		},
		Report:   Report{Format: report.FormatWeeklyDays, Prompt: "default"},
		Pipeline: Pipeline{Mode: ModeLocal, Remote: Remote{Trigger: TriggerWebhook, DriveFormat: DriveDocx}},
		Archive: Archive{
			Enabled:         true,
			Grace:           "7d",
			Name:            "archive/{{.Year}}.zip",
			Include:         []string{"logs", "events"},
			RemoveOriginals: true,
			SendToOutputs:   true,
		},
		Diffs: Diffs{Mode: DiffsOff, MaxLines: 400},
	}
}

// Output returns the first [[outputs]] section of type typ, or nil.
func (c *Config) Output(typ string) Section {
	for _, s := range c.Outputs {
		if s.String(KindOutput.Selector()) == typ {
			return s
		}
	}
	return nil
}

// WantsBot reports whether c runs devtrack bot: local mode with a Telegram output.
func (c *Config) WantsBot() bool {
	return c.Pipeline.Mode == ModeLocal && c.Output("telegram") != nil
}

// Location returns the configured time zone, or the system's when none is set.
func (c *Config) Location() (*time.Location, error) {
	if c.Timezone == "" {
		return time.Local, nil
	}
	return time.LoadLocation(c.Timezone)
}

// GraceDuration returns the archive grace period.
func (a Archive) GraceDuration() (time.Duration, error) {
	return parseDuration(a.Grace)
}
