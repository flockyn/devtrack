package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/flockyn/devtrack/internal/archive"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/host"
	_ "github.com/flockyn/devtrack/internal/plugin/host/github" // registers the plugin
	_ "github.com/flockyn/devtrack/internal/plugin/host/gitlab" // registers the plugin
	"github.com/flockyn/devtrack/internal/plugin/llm"
	_ "github.com/flockyn/devtrack/internal/plugin/llm/anthropic" // registers the plugin
	_ "github.com/flockyn/devtrack/internal/plugin/llm/ollama"    // registers the plugin
	_ "github.com/flockyn/devtrack/internal/plugin/llm/openai"    // registers the plugin
	"github.com/flockyn/devtrack/internal/plugin/output"
	_ "github.com/flockyn/devtrack/internal/plugin/output/file"   // registers the plugin
	_ "github.com/flockyn/devtrack/internal/plugin/output/gdrive" // registers the plugin
	"github.com/flockyn/devtrack/internal/plugin/output/gitrepo"
	_ "github.com/flockyn/devtrack/internal/plugin/output/telegram" // registers the plugin
	_ "github.com/flockyn/devtrack/internal/plugin/output/webhook"  // registers the plugin
	"github.com/flockyn/devtrack/internal/remote"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/store"
)

// NewLookup makes the lookup of the hosts in cfg, waiting for unreachable
// ones until the schedule's wait deadline on the day of now; with none set,
// it does not wait.
func NewLookup(cfg *config.Config, now time.Time) (Lookup, error) {
	zone, err := cfg.Location()
	if err != nil {
		return Lookup{}, err
	}
	l := Lookup{Aliases: cfg.Collect.Aliases}
	if cfg.Schedule.WaitDeadline != "" {
		at, err := time.Parse("15:04", cfg.Schedule.WaitDeadline)
		if err != nil {
			return Lookup{}, fmt.Errorf("wait_deadline: %w", err)
		}
		now = now.In(zone)
		l.Deadline = time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, zone)
	}
	for _, s := range cfg.Hosts {
		h, err := plugin.Build[host.Host](config.KindHost, s)
		if err != nil {
			return Lookup{}, err
		}
		u := s.String("url")
		l.Hosts = append(l.Hosts, Target{
			Name: cmp.Or(u, s.String("type")), URL: u, VPN: s.Bool("requires_vpn"), Unverified: host.Unverified(s), Mine: s.Bool("mine"),
			Host: h,
		})
	}
	return l, nil
}

// NewMerger makes the day merger from the report and llm sections of cfg.
// Without an llm section it always uses the plain list.
func NewMerger(cfg *config.Config) (report.Merger, error) {
	var m report.Merger
	var err error
	if m.Format, err = loadFormat(cfg.Report.Format); err != nil {
		return m, err
	}
	prompt := cfg.Report.Prompt
	if prompt != report.DefaultPrompt {
		if prompt, err = platform.ExpandHome(prompt, platform.SystemEnv().Home); err != nil {
			return m, fmt.Errorf("report.prompt %w", err)
		}
	}
	if m.Prompt, err = report.LoadPrompt(prompt); err != nil {
		return m, err
	}
	if cfg.LLM == nil {
		return m, nil
	}
	m.Language = cfg.LLM.String("language")
	m.LLM, err = plugin.Build[llm.LLM](config.KindLLM, cfg.LLM)
	return m, err
}

// loadFormat loads a built-in format by name, or a template directory.
func loadFormat(name string) (*report.Format, error) {
	if name == report.FormatWeeklyDays || name == report.FormatDaily {
		return report.LoadFormat(name, nil)
	}
	dir, err := platform.ExpandHome(name, platform.SystemEnv().Home)
	if err != nil {
		return nil, fmt.Errorf("report.format %w", err)
	}
	return report.LoadFormat(filepath.Base(dir), os.DirFS(filepath.Dir(dir)))
}

// NewReporter makes the reporter of the log repo and report sections of cfg.
func NewReporter(cfg *config.Config) (Reporter, error) {
	m, err := NewMerger(cfg)
	if err != nil {
		return Reporter{}, err
	}
	dir, err := logrepo.Dir(cfg.LogRepo)
	if err != nil {
		return Reporter{}, err
	}
	return Reporter{Merger: m, Dir: dir, Filename: cfg.Report.Filename, DriveFormat: cfg.Pipeline.Remote.DriveFormat}, nil
}

// UseLogRepo makes the run sync repo and publish the report settings with
// each push, committing even when nothing changed with the push trigger. In
// local mode the push only writes, and the gitrepo output commits both.
func (d *Daily) UseLogRepo(repo *logrepo.Repo) error {
	settings, err := d.Reporter.Settings()
	if err != nil {
		return err
	}
	repo.Settings = settings
	push := repo.Write
	if d.Mode == config.ModeRemote {
		push = repo.Sync
	}
	d.Push = func(ctx context.Context, through time.Time) error {
		repo.Changes = d.changeRecords()
		repo.AlwaysCommit = d.PushStarts
		return push(ctx, through)
	}
	if d.Mode == config.ModeRemote {
		return nil
	}
	d.Outputs = append([]output.Output{gitrepo.New(repo)}, d.Outputs...)
	return nil
}

// changeRecords returns the changes found as the log repo records of the
// run's day, each with the name of the repo its branch was pushed from.
func (d *Daily) changeRecords() *logrepo.Changes {
	repos := repoOfRemote(d.Events)
	c := &logrepo.Changes{Day: d.Day, Looked: d.Found.Looked}
	for _, ch := range d.Found.Changes {
		c.Records = append(c.Records, logrepo.Change{
			Repo: repos[ch.Branch.Remote], Remote: ch.Branch.Remote, Branch: ch.Branch.Name, Number: ch.Number,
			Title: ch.Title, State: ch.State, URL: ch.URL, Pipeline: ch.Pipeline, Project: ch.Project, Role: ch.Role, Approved: ch.Approved,
		})
	}
	return c
}

// UseOutputs adds the outputs configured in cfg, after any already set, and
// asks through the first one that can ask. Outputs without a plugin yet are
// logged and skipped.
func (d *Daily) UseOutputs(cfg *config.Config) error {
	outs, err := NewOutputs(cfg, d.Log)
	if err != nil {
		return err
	}
	for _, o := range outs {
		d.Outputs = append(d.Outputs, o)
		if a, ok := o.(output.Asker); ok && d.Lookup.Asker == nil {
			d.Lookup.Asker = a
		}
	}
	return nil
}

// NewOutputs builds the outputs configured in cfg, logging to log the ones
// without a plugin yet and skipping them.
func NewOutputs(cfg *config.Config, log io.Writer) ([]output.Output, error) {
	var outs []output.Output
	for _, s := range cfg.Outputs {
		o, err := plugin.Build[output.Output](config.KindOutput, s)
		if errors.Is(err, plugin.ErrUnknown) {
			_, _ = fmt.Fprintf(log, "outputs: %s is not supported yet; skipped\n", s.String(config.KindOutput.Selector()))
			continue
		}
		if err != nil {
			return nil, err
		}
		outs = append(outs, o)
	}
	return outs, nil
}

// NewArchiver makes the archiver of the archive and log repo sections of
// cfg, deleting pushed local events from s, and makes repo's sync leave the
// archived years out.
func NewArchiver(cfg *config.Config, repo *logrepo.Repo, s *store.Store) (*archive.Archiver, error) {
	dir, err := logrepo.Dir(cfg.LogRepo)
	if err != nil {
		return nil, err
	}
	a := &archive.Archiver{Config: cfg.Archive, Dir: dir, Repo: repo, Store: s}
	repo.Archived = a.Archived
	return a, nil
}

// UseRemote makes a remote mode run call the pipeline.remote webhook (or leave
// it to the push with trigger "push") and ask through its decision endpoint,
// instead of any output. It leaves a local mode run alone.
func (d *Daily) UseRemote(cfg *config.Config) error {
	if cfg.Pipeline.Mode != config.ModeRemote {
		return nil
	}
	secret, err := cfg.Pipeline.Remote.Secret.Resolve()
	if err != nil {
		return fmt.Errorf("pipeline.remote.secret: %w", err)
	}
	c := remote.Client{Webhook: cfg.Pipeline.Remote.Webhook, Secret: secret}
	d.Notify = c.Notify
	d.PushStarts = cfg.Pipeline.Remote.Trigger == config.TriggerPush
	d.Lookup.Asker = remote.Decisions{Client: c, Day: d.Day, Every: time.Minute}
	return nil
}
