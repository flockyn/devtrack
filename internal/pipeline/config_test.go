package pipeline_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/internal/plugin/host/github"
	"github.com/flockyn/devtrack/internal/plugin/host/gitlab"
	"github.com/flockyn/devtrack/internal/plugin/output/telegram"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
)

func TestNewLookupBuildsTheConfiguredHosts(t *testing.T) {
	cfg := config.Default()
	cfg.Timezone = "Europe/Berlin"
	cfg.Schedule.WaitDeadline = "19:30"
	cfg.Collect.Aliases = map[string]string{"~/code/shop": "Shop"}
	cfg.Hosts = []config.Section{
		{"type": "gitlab", "url": "https://gitlab.example.com", "token": "secret", "requires_vpn": true, "ssl_verify": false, "mine": true},
		{"type": "github", "token": "secret"},
	}
	zone, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)

	l, err := pipeline.NewLookup(&cfg, time.Date(2026, 3, 2, 17, 5, 0, 0, zone))

	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 3, 2, 19, 30, 0, 0, zone), l.Deadline)
	assert.Equal(t, map[string]string{"~/code/shop": "Shop"}, l.Aliases)
	require.Len(t, l.Hosts, 2)
	assert.Equal(t, "https://gitlab.example.com", l.Hosts[0].Name)
	assert.Equal(t, "https://gitlab.example.com", l.Hosts[0].URL)
	assert.True(t, l.Hosts[0].VPN)
	assert.True(t, l.Hosts[0].Unverified)
	assert.True(t, l.Hosts[0].Mine)
	assert.IsType(t, &gitlab.Host{}, l.Hosts[0].Host)
	assert.Equal(t, "github", l.Hosts[1].Name)
	assert.False(t, l.Hosts[1].VPN)
	assert.False(t, l.Hosts[1].Unverified)
	assert.False(t, l.Hosts[1].Mine)
	assert.IsType(t, &github.Host{}, l.Hosts[1].Host)
}

func TestNewLookupWithAnEmptyWaitDeadlineDoesNotWait(t *testing.T) {
	cfg := config.Default()
	cfg.Schedule.WaitDeadline = ""

	l, err := pipeline.NewLookup(&cfg, time.Date(2026, 3, 2, 17, 5, 0, 0, time.UTC))

	require.NoError(t, err)
	assert.True(t, l.Deadline.IsZero(), "no deadline to wait until")
}

func TestNewLookupRejectsAnUnbuildableHost(t *testing.T) {
	cfg := config.Default()
	cfg.Hosts = []config.Section{{"type": "gitlab", "url": "https://gitlab.example.com", "token": "env:DEVTRACK_PIPELINE_TEST_UNSET"}}

	_, err := pipeline.NewLookup(&cfg, time.Now())

	assert.ErrorContains(t, err, "gitlab token")
}

func TestNewMergerWithoutAnLLM(t *testing.T) {
	cfg := config.Default()

	m, err := pipeline.NewMerger(&cfg)

	require.NoError(t, err)
	assert.Nil(t, m.LLM)
	assert.Equal(t, report.FormatWeeklyDays, m.Format.Name)
	def, err := report.LoadPrompt(report.DefaultPrompt)
	require.NoError(t, err)
	assert.Equal(t, def, m.Prompt)
}

func TestNewMergerBuildsTheConfiguredLLM(t *testing.T) {
	prompt := filepath.Join(t.TempDir(), "prompt.md")
	require.NoError(t, os.WriteFile(prompt, []byte("Merge it.\n"), 0o600))
	cfg := config.Default()
	cfg.Report.Format = report.FormatDaily
	cfg.Report.Prompt = prompt
	cfg.LLM = config.Section{"provider": "anthropic", "api_key": "secret", "language": "Indonesian"}

	m, err := pipeline.NewMerger(&cfg)

	require.NoError(t, err)
	assert.Equal(t, "*anthropic.LLM", fmt.Sprintf("%T", m.LLM), "registered without the test importing it")
	assert.Equal(t, "Indonesian", m.Language)
	assert.Equal(t, "Merge it.\n", m.Prompt)
	assert.Equal(t, report.FormatDaily, m.Format.Name)
}

func TestNewMergerLoadsACustomFormat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mine")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, report.FileTemplate), []byte("# Log\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, report.DayTemplate), []byte("## {{.Heading}}\n"), 0o600))
	cfg := config.Default()
	cfg.Report.Format = dir

	m, err := pipeline.NewMerger(&cfg)

	require.NoError(t, err)
	assert.Equal(t, "mine", m.Format.Name)
}

func TestNewReporterUsesTheLogRepoAndTheFilename(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cfg := config.Default()
	cfg.LogRepo.Path = "~/worklog"
	cfg.Report.Filename = report.DailyFilename

	r, err := pipeline.NewReporter(&cfg)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "worklog"), r.Dir)
	assert.Equal(t, report.DailyFilename, r.Filename)
	assert.Equal(t, report.FormatWeeklyDays, r.Merger.Format.Name)
}

func TestNewReporterPublishesTheDriveFormat(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cfg := config.Default()
	cfg.LogRepo.Path = "~/worklog"
	cfg.Pipeline.Remote.DriveFormat = "pdf"

	r, err := pipeline.NewReporter(&cfg)
	require.NoError(t, err)
	settings, err := r.Settings()

	require.NoError(t, err)
	assert.Contains(t, string(settings["report.toml"]), "\ndrive = 'pdf'\n")
}

func TestUseOutputsAddsTheBuiltOutputsAndAsksThroughTelegram(t *testing.T) {
	t.Setenv("DEVTRACK_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Outputs = []config.Section{
		{"type": "gdrive", "client_id": "id", "client_secret": "secret"},
		{"type": "webhook", "url": "https://example.com/hook"},
		{"type": "pigeon"},
		{"type": "telegram", "token": "123456:test-token", "chat_id": int64(42)},
	}
	var log bytes.Buffer
	d := &pipeline.Daily{Log: &log}

	require.NoError(t, d.UseOutputs(&cfg))

	require.Len(t, d.Outputs, 3)
	assert.Equal(t, "*gdrive.GDrive", fmt.Sprintf("%T", d.Outputs[0]), "built through the registry alone")
	assert.Equal(t, "*webhook.Output", fmt.Sprintf("%T", d.Outputs[1]))
	assert.IsType(t, &telegram.Telegram{}, d.Outputs[2])
	assert.Same(t, d.Outputs[2], d.Lookup.Asker)
	assert.Equal(t, "outputs: pigeon is not supported yet; skipped\n", log.String())
}

func TestUseOutputsRejectsAnUnbuildableOutput(t *testing.T) {
	cfg := config.Default()
	cfg.Outputs = []config.Section{{"type": "telegram", "token": "env:DEVTRACK_PIPELINE_TEST_UNSET", "chat_id": int64(42)}}

	err := (&pipeline.Daily{}).UseOutputs(&cfg)

	assert.ErrorContains(t, err, "telegram token")
}

// pushTwice builds a run from a config of mode with the push trigger, as
// the daily command does, pushes its day twice with nothing new between, as
// the run's outputs too, and returns the log repo remote's commit subjects.
func pushTwice(t *testing.T, mode string) string {
	t.Helper()
	fixtures.IsolateGit(t)
	dir := t.TempDir()
	remote := filepath.Join(dir, "log.git")
	fixtures.Git(t, dir, "init", "-q", "--bare", remote)
	day := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	paths := platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}
	s := store.New(paths, time.UTC)
	require.NoError(t, s.Append(t.Context(), event.Event{Type: event.Note, Time: day.Add(-time.Hour), Kind: "work", Text: "a"}.Sealed()))
	format, err := report.LoadFormat(report.FormatWeeklyDays, nil)
	require.NoError(t, err)
	cfg := config.Default()
	cfg.Pipeline = config.Pipeline{Mode: mode, Remote: config.Remote{Trigger: config.TriggerPush, Secret: "s3cret"}}
	d := &pipeline.Daily{Day: day, Mode: cfg.Pipeline.Mode, Store: s, Reporter: pipeline.Reporter{Merger: report.Merger{Format: format}}}
	require.NoError(t, d.UseRemote(&cfg))
	require.NoError(t, d.UseLogRepo(logrepo.New(config.LogRepo{Path: filepath.Join(dir, "log"), Remote: remote}, s, paths.State)))

	for range 2 {
		require.NoError(t, d.Push(t.Context(), day))
		for _, o := range d.Outputs {
			require.NoError(t, o.Publish(t.Context(), output.Report{Day: day}))
		}
	}

	return fixtures.Git(t, remote, "log", "--format=%s")
}

func TestUseLogRepoWithThePushTriggerCommitsEveryPush(t *testing.T) {
	assert.Equal(t, "chore: events through 2026-12-01\nchore: events through 2026-12-01", pushTwice(t, config.ModeRemote))
}

func TestUseLogRepoInLocalModeCommitsOnlyChanges(t *testing.T) {
	assert.Equal(t, "chore: events through 2026-12-01", pushTwice(t, config.ModeLocal))
}
