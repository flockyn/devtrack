package config

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/report"
)

var (
	weekdays        = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	archiveIncludes = []string{"logs", "events"}
	// sampleDate renders file name patterns to check them.
	sampleDate = time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)
)

func validate(ps *problems, c *Config) {
	validateTop(ps, c)
	validateCollect(ps, c.Collect)
	validateSchedule(ps, c.Schedule)
	validateReport(ps, c.Report)
	validatePipeline(ps, c.Pipeline)
	validateArchive(ps, c.Archive)
	validateLogRepo(ps, c.LogRepo)
	validateDiffs(ps, c.Diffs)
	for i, s := range c.Hosts {
		sectionCheck{ps: ps, kind: KindHost, path: fmt.Sprintf("hosts[%d]", i)}.run(s)
	}
	if c.LLM != nil {
		sectionCheck{ps: ps, kind: KindLLM, path: "llm"}.run(c.LLM)
	}
	for i, s := range c.Outputs {
		sectionCheck{ps: ps, kind: KindOutput, path: fmt.Sprintf("outputs[%d]", i)}.run(s)
	}
}

func validateTop(ps *problems, c *Config) {
	switch {
	case c.Version == Version:
	case c.Version == 0:
		ps.add("version", "missing; add version = %d", Version)
	case c.Version > Version:
		ps.add("version", "%v", event.NewerVersion("config", c.Version, Version))
	default:
		ps.add("version", "unsupported version %d; this build reads version %d", c.Version, Version)
	}
	if _, err := c.Location(); err != nil {
		ps.add("timezone", "unknown time zone %q; use an IANA name such as \"Europe/Berlin\"", c.Timezone)
	}
	for i, id := range c.Identities {
		if !strings.Contains(id, "@") {
			ps.add(fmt.Sprintf("identities[%d]", i), "%q is not an email address", id)
		}
	}
}

func validateCollect(ps *problems, c Collect) {
	for i, p := range c.Redaction.Patterns {
		if _, err := regexp.Compile(p); err != nil {
			ps.add(fmt.Sprintf("collect.redaction.patterns[%d]", i), "invalid regular expression: %v", err)
		}
	}
	for i, r := range c.Roots {
		if r == "" {
			ps.add(fmt.Sprintf("collect.roots[%d]", i), "empty path")
		}
	}
}

func validateSchedule(ps *problems, s Schedule) {
	for i, d := range s.Days {
		if !slices.Contains(weekdays, d) {
			ps.add(fmt.Sprintf("schedule.days[%d]", i), "%q is not a day; use %s", d, strings.Join(weekdays, ", "))
		}
	}
	start, err := time.Parse("15:04", s.Time)
	if err != nil {
		ps.add("schedule.time", "%q is not a time; use HH:MM, such as \"17:00\"", s.Time)
	}
	if s.WaitDeadline == "" {
		return
	}
	deadline, err2 := time.Parse("15:04", s.WaitDeadline)
	switch {
	case err2 != nil:
		ps.add("schedule.wait_deadline", "%q is not a time; use HH:MM, such as \"19:00\"", s.WaitDeadline)
	case err == nil && !deadline.After(start):
		ps.add("schedule.wait_deadline", "must be later than schedule.time (%s)", s.Time)
	}
}

func validateReport(ps *problems, r Report) {
	if r.Prompt == "" {
		ps.add("report.prompt", "empty; use \"default\" or a prompt file")
	}
	switch {
	case r.Format == "":
		ps.add("report.format", "empty; use %s, %s or a template directory", report.FormatWeeklyDays, report.FormatDaily)
	case r.Filename == "":
		ps.add("report.filename", "missing; a custom format needs a file name pattern")
	default:
		if _, err := report.RenderFilename(r.Filename, sampleDate); err != nil {
			ps.add("report.filename", "%v", err)
		}
	}
}

func validatePipeline(ps *problems, p Pipeline) {
	switch p.Mode {
	case ModeLocal:
	case ModeRemote:
		if p.Remote.Webhook == "" {
			ps.add("pipeline.remote.webhook", "missing; remote mode needs a webhook")
		}
	default:
		ps.add("pipeline.mode", "%q is not a mode; use %s or %s", p.Mode, ModeLocal, ModeRemote)
	}
	if p.Remote.Webhook != "" {
		if err := checkURL(p.Remote.Webhook); err != nil {
			ps.add("pipeline.remote.webhook", "%v", err)
		}
	}
	if p.Remote.Trigger != TriggerWebhook && p.Remote.Trigger != TriggerPush {
		ps.add("pipeline.remote.trigger", "%q is not a trigger; use %s or %s", p.Remote.Trigger, TriggerWebhook, TriggerPush)
	}
	if !slices.Contains(DriveFormats, p.Remote.DriveFormat) {
		ps.add("pipeline.remote.drive_format", "%q is not a Drive format; use %s or %s", p.Remote.DriveFormat,
			strings.Join(DriveFormats[:len(DriveFormats)-1], ", "), DriveFormats[len(DriveFormats)-1])
	}
	if err := p.Remote.Secret.check(); err != nil {
		ps.add("pipeline.remote.secret", "%v", err)
	}
}

func validateArchive(ps *problems, a Archive) {
	if _, err := a.GraceDuration(); err != nil {
		ps.add("archive.grace", "%v", err)
	}
	if _, err := report.RenderFilename(a.Name, sampleDate); err != nil {
		ps.add("archive.name", "%v", err)
	}
	for i, inc := range a.Include {
		if !slices.Contains(archiveIncludes, inc) {
			ps.add(fmt.Sprintf("archive.include[%d]", i), "%q is not archivable; use %s", inc, strings.Join(archiveIncludes, ", "))
		}
	}
	if a.LocalRetention < 0 {
		ps.add("archive.local_retention", "must be 0 or more days")
	}
}

var diffModes = []string{DiffsOff, DiffsStats, DiffsLines}

func validateDiffs(ps *problems, d Diffs) {
	checkDiffMode(ps, "diffs.mode", d.Mode)
	if d.MaxLines < 1 {
		ps.add("diffs.max_lines", "must be 1 or more")
	}
	for i, p := range d.Exclude {
		checkGlob(ps, fmt.Sprintf("diffs.exclude[%d]", i), p)
	}
	for i, o := range d.Override {
		key := fmt.Sprintf("diffs.override[%d]", i)
		switch {
		case o.Path == "" && o.Host == "":
			ps.add(key, "set path or host")
		case o.Path != "" && o.Host != "":
			ps.add(key, "set path or host, not both")
		case o.Path != "":
			checkGlob(ps, key+".path", o.Path)
		case !hostName.MatchString(o.Host):
			ps.add(key+".host", "%q is not a host name; use one such as \"gitlab.example.com\"", o.Host)
		}
		checkDiffMode(ps, key+".mode", o.Mode)
	}
}

// hostName matches a host name, with an optional port.
var hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]+)?$`)

func checkDiffMode(ps *problems, key, mode string) {
	if !slices.Contains(diffModes, mode) {
		ps.add(key, "%q is not a mode; use %s, %s or %s", mode, DiffsOff, DiffsStats, DiffsLines)
	}
}

// checkGlob reports an empty pattern or one path.Match cannot read.
func checkGlob(ps *problems, key, pattern string) {
	if pattern == "" {
		ps.add(key, "empty pattern")
		return
	}
	if _, err := path.Match(pattern, ""); err != nil {
		ps.add(key, "%q is not a glob pattern", pattern)
	}
}

// validateLogRepo rejects a relative path, which would follow the working
// directory; a leading ~ is expanded when the repo is used.
func validateLogRepo(ps *problems, l LogRepo) {
	if relativePath(l.Path) {
		ps.add("log_repo.path", "%q is relative; use an absolute path or one starting with ~/", l.Path)
	}
}

// relativePath reports whether p is set but neither absolute nor under ~.
func relativePath(p string) bool {
	return p != "" && !filepath.IsAbs(p) && !strings.HasPrefix(p, "~")
}

func checkURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%q is not an http or https URL", redactURL(s))
	}
	return nil
}

// parseDuration accepts whole days ("7d") as well as Go durations ("36h").
func parseDuration(s string) (time.Duration, error) {
	if days, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.Atoi(days)
		if err == nil && n >= 0 {
			return time.Duration(n) * 24 * time.Hour, nil
		}
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, errors.New(strconv.Quote(s) + " is not a duration; use days such as \"7d\" or hours such as \"36h\"")
	}
	return d, nil
}
