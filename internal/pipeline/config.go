package pipeline

import (
	"cmp"
	"fmt"
	"time"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/host"
	_ "github.com/flockyn/devtrack/internal/plugin/host/github" // registers the plugin
	_ "github.com/flockyn/devtrack/internal/plugin/host/gitlab" // registers the plugin
	_ "github.com/flockyn/devtrack/internal/plugin/llm/ollama"  // registers the plugin
	_ "github.com/flockyn/devtrack/internal/plugin/llm/openai"  // registers the plugin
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
