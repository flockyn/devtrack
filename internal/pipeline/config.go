package pipeline

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"time"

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
	"github.com/flockyn/devtrack/internal/plugin/output/gitrepo"
	"github.com/flockyn/devtrack/internal/report"
)

// NewLookup makes the lookup of the hosts in cfg, waiting for unreachable
// ones until the schedule's wait deadline on the day of now.
func NewLookup(cfg *config.Config, now time.Time) (Lookup, error) {
	zone, err := cfg.Location()
	if err != nil {
		return Lookup{}, err
	}
	at, err := time.Parse("15:04", cfg.Schedule.WaitDeadline)
	if err != nil {
		return Lookup{}, fmt.Errorf("wait_deadline: %w", err)
	}
	now = now.In(zone)
	l := Lookup{Deadline: time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, zone)}
	for _, s := range cfg.Hosts {
		h, err := plugin.Build[host.Host](config.KindHost, s)
		if err != nil {
			return Lookup{}, err
		}
		u := s.String("url")
		l.Hosts = append(l.Hosts, Target{
			Name: cmp.Or(u, s.String("type")), URL: u, VPN: s.Bool("requires_vpn"), Unverified: host.Unverified(s), Host: h,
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
	dir, err := platform.ExpandHome(cfg.LogRepo.Path, platform.SystemEnv().Home)
	if err != nil {
		return Reporter{}, fmt.Errorf("log_repo.path %w", err)
	}
	return Reporter{Merger: m, Dir: dir, Filename: cfg.Report.Filename}, nil
}

// UseLogRepo makes the run sync repo and publish the report settings with
// each push. In local mode the push only writes, and the gitrepo output
// commits the events and the report together.
func (d *Daily) UseLogRepo(repo *logrepo.Repo) error {
	settings, err := d.Reporter.Merger.Settings(d.Reporter.Filename)
	if err != nil {
		return err
	}
	repo.Settings = settings
	if d.Mode == config.ModeRemote {
		d.Push = repo.Sync
		return nil
	}
	d.Push = repo.Write
	d.Outputs = append([]output.Output{gitrepo.New(repo)}, d.Outputs...)
	return nil
}
