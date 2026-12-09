package config

import (
	"slices"

	"github.com/pelletier/go-toml/v2"
)

// Field is one key Settings shows: its type, a one-line description and
// its default.
type Field struct {
	Path        string    // such as "schedule.time"; relative to the entry for an entry's key
	Type        ValueType // how it is edited
	Choices     []string  // the values of a TypeChoice, or those a TypeChoices picks from
	About       string    // one line
	Default     any       // the value when unset, as decoded; nil for none
	DefaultText string    // what the default is, when Default cannot say it
	Install     bool      // takes effect only after devtrack install
	Required    bool      // must be set in an entry
}

// List is a list of entries in a group: plugin entries of Kind, or, for
// an empty Kind, tables with Fields.
type List struct {
	Table  string // the array table, or the one table when Single
	Kind   Kind
	Single bool    // one table, such as [llm], not an array of entries
	Noun   string  // what one entry is called, such as "host"
	Fields []Field // each entry's keys when Kind is empty
}

// Group is one section of the config as Settings shows it.
type Group struct {
	Name   string
	About  string // what the section is for, in a few words
	Fields []Field
	List   *List
}

var diffModeChoices = []string{DiffsOff, DiffsStats, DiffsLines}

// Groups returns the config's sections in order, each field's default taken from [Default].
func Groups() []Group {
	groups := []Group{
		{Name: "General", About: "the time zone and whose work it is", Fields: []Field{
			{Path: "timezone", About: "IANA time zone for day and week boundaries, such as Europe/Berlin.", DefaultText: "the system's", Install: true},
			{Path: "identities", Type: TypeStrings, About: "Email addresses whose Git activity is recorded."},
		}},
		{Name: "Collect", About: "which repositories are tracked", Fields: []Field{
			{Path: "collect.roots", Type: TypeStrings, About: "Folders whose repositories are tracked.", Install: true},
			{Path: "collect.exclude", Type: TypeStrings, About: "Glob patterns of repositories to leave out; ** matches any folders."},
			{Path: "collect.aliases", Type: TypeMap, About: "Repository path = display name; others are named after their folder."},
			{Path: "collect.redaction.enabled", Type: TypeBool, About: "Mask matches of the patterns before an event is stored."},
			{Path: "collect.redaction.patterns", Type: TypeStrings, About: `Regular expressions to mask, such as (?i)customer-\d+.`},
		}},
		{Name: "Schedule", About: "when the daily run happens", Fields: []Field{
			{Path: "schedule.days", Type: TypeChoices, Choices: slices.Clone(weekdays), About: "Days to run, from mon to sun.", Install: true},
			{Path: "schedule.time", About: "Time of the daily run, HH:MM, in the configured time zone.", Install: true},
			{Path: "schedule.wait_deadline", About: "Until when a run waits for a host behind a VPN; empty skips it at once."},
		}},
		{Name: "Log repo", About: "the Git repository your log is written to", Fields: []Field{
			{Path: "log_repo.path", About: "Local clone, an absolute path or one starting with ~/."},
			{Path: "log_repo.remote", About: "The repository's URL, such as git@example.com:you/worklog.git."},
		}},
		{Name: "Report", About: "the report's format, prompt and file name", Fields: []Field{
			{Path: "report.format", About: "weekly-days, daily, or the path of a template directory."},
			{Path: "report.prompt", About: "default for the built-in prompt, or the path of a prompt file."},
			{Path: "report.filename", About: "File name pattern in the log repo; required with a template directory.", DefaultText: "per format"},
		}},
		{Name: "Pipeline", About: "where the daily summary runs", Fields: []Field{
			{Path: "pipeline.mode", Type: TypeChoice, Choices: []string{ModeLocal, ModeRemote},
				About: "local writes and sends the report; remote pushes the day and calls n8n."},
			{Path: "pipeline.remote.webhook", Type: TypeURL, About: "The n8n daily webhook; required in remote mode."},
			{Path: "pipeline.remote.secret", Type: TypeSecret, About: "Signs every request to the webhook."},
			{Path: "pipeline.remote.trigger", Type: TypeChoice, Choices: []string{TriggerWebhook, TriggerPush},
				About: "What starts the report: the webhook call, or the log repo's push."},
			{Path: "pipeline.remote.drive_format", Type: TypeChoice, Choices: slices.Clone(DriveFormats),
				About: "Format of the Drive copy n8n makes; gdoc keeps the Google Doc, md uploads the report file."},
		}},
		{Name: "Code hosts", About: "where merge and pull requests are looked up",
			List: &List{Table: string(KindHost), Kind: KindHost, Noun: "host"}},
		{Name: "LLM", About: "the model that writes the daily summary",
			List: &List{Table: string(KindLLM), Kind: KindLLM, Noun: "model", Single: true}},
		{Name: "Outputs", About: "where the report goes besides the log repo",
			List: &List{Table: string(KindOutput), Kind: KindOutput, Noun: "output"}},
		{Name: "Archive", About: "the year-end archive", Fields: []Field{
			{Path: "archive.enabled", Type: TypeBool, About: "Archive the previous year from the daily run once it is due."},
			{Path: "archive.grace", About: "Wait after the year's last ISO week: days (7d) or a duration (36h)."},
			{Path: "archive.name", About: "Path of the zip in the log repo, a pattern like report.filename."},
			{Path: "archive.include", Type: TypeChoices, Choices: slices.Clone(archiveIncludes), About: "What goes in: report files (logs) and event files (events)."},
			{Path: "archive.remove_originals", Type: TypeBool, About: "Delete the archived files from the log repo once the zip is verified."},
			{Path: "archive.send_to_outputs", Type: TypeBool, About: "Hand the zip to the outputs that take it."},
			{Path: "archive.local_retention", Type: TypeInt, About: "Days to keep local events of archived years; 0 deletes them."},
		}},
		{Name: "Diffs", About: "what the report learns of each commit's changes", Fields: []Field{
			{Path: "diffs.mode", Type: TypeChoice, Choices: diffModeChoices,
				About: "off records nothing; stats adds files and line counts; lines adds the changed lines."},
			{Path: "diffs.max_lines", Type: TypeInt, About: "Changed lines kept per commit; a commit with more is recorded as stats."},
			{Path: "diffs.exclude", Type: TypeStrings, About: "Path globs whose files keep only their path and line counts."},
			{Path: "diffs.strict", Type: TypeBool, About: "Drop all lines of a file the secret filter finds anything in."},
		}, List: &List{Table: "diffs.override", Noun: "override", Fields: []Field{
			{Path: "path", About: "Folder glob of the repos, such as ~/code/oss/**; or set host."},
			{Path: "host", About: "Code host of the repos' origin, such as gitlab.example.com; or set path."},
			{Path: "mode", Type: TypeChoice, Choices: diffModeChoices, About: "The diff mode of the matching repos.", Required: true},
		}}},
	}
	fillDefaults(groups)
	return groups
}

// fillDefaults sets each field's Default from Default.
func fillDefaults(groups []Group) {
	data, err := toml.Marshal(Default())
	if err != nil {
		return
	}
	defaults, err := ParseDoc(data)
	if err != nil {
		return
	}
	for _, g := range groups {
		for i, f := range g.Fields {
			if v, ok := defaults.Value(f.Path); ok && !empty(v) {
				g.Fields[i].Default = v
			}
		}
	}
}

// empty reports whether v is an empty string or list, which is no default.
func empty(v any) bool {
	switch v := v.(type) {
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	}
	return false
}

// EntryFields returns the keys of the plugin name of kind, required ones
// first in their order and then the others by name, or nil for an unknown plugin.
func EntryFields(kind Kind, name string) []Field {
	spec, ok := Lookup(kind, name)
	if !ok {
		return nil
	}
	field := func(key string) Field {
		return Field{Path: key, Type: spec.Keys[key], About: spec.About[key], Default: spec.Defaults[key],
			Required: slices.Contains(spec.Required, key)}
	}
	var fields []Field
	for _, key := range spec.Required {
		fields = append(fields, field(key))
	}
	keys := make([]string, 0, len(spec.Keys))
	for key := range spec.Keys {
		if !slices.Contains(spec.Required, key) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		fields = append(fields, field(key))
	}
	return fields
}

// MaskValue returns s, a value of type vt, safe to show: a literal secret
// becomes Mask and a password in a URL is masked.
func MaskValue(vt ValueType, s string) string {
	if vt == TypeSecret {
		return string(Secret(s).Masked())
	}
	return redactURL(s)
}
