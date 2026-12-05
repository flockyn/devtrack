package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/bot"
	"github.com/flockyn/devtrack/internal/botapi"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/internal/report"
)

func newBotCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "bot",
		Short: "Answer Telegram commands and buttons until stopped",
		Long: `Long-polls the Telegram output's bot and answers its chat: /today, /week,
/status and /add <text>, with the same text as devtrack add. It also takes
the presses on the daily run's VPN question. devtrack install runs it as a
service when a Telegram output is configured.`,
		Args: cobra.NoArgs,
		RunE: runBot,
	}
}

func runBot(cmd *cobra.Command, _ []string) error {
	path, cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}
	s := outputOfType(cfg, "telegram")
	if s == nil {
		return errors.New("no Telegram output; add an [[outputs]] section with type telegram")
	}
	token, err := s.Secret("token").Resolve()
	if err != nil {
		return err
	}
	paths, err := platform.DefaultPaths()
	if err != nil {
		return err
	}
	self := func(args ...string) bot.Command {
		return func(ctx context.Context, arg string) (string, error) {
			all := slices.Concat([]string{"--" + configFlag + "=" + path}, args)
			if arg != "" {
				all = append(all, arg)
			}
			return runSelf(ctx, all)
		}
	}
	b := &bot.Bot{
		API: botapi.New(token, s.String("base_url")), ChatID: s.Int("chat_id"), State: paths.State,
		Commands: map[string]bot.Command{
			"add": self("add", "--"), "status": self("status"), "today": self("report", "preview"),
			"week": func(context.Context, string) (string, error) { return weekFile(path) },
		},
	}
	return b.Run(cmd.Context())
}

// newService returns the service backend for the running system.
var newService = func(ctx context.Context) (scheduler.Service, error) {
	return platform.NewService(ctx, platform.SystemEnv(), scheduler.Exec{})
}

// installBot keeps the bot running in local mode with a Telegram output, or
// says why it could not.
func installBot(cmd *cobra.Command, cfg *config.Config, binary string) error {
	if !wantsBot(cfg) {
		return nil
	}
	p := &printer{w: cmd.OutOrStdout()}
	s, err := newService(cmd.Context())
	if errors.Is(err, scheduler.ErrUnsupported) {
		p.printf("Bot not started: running it as a service is not supported here; run devtrack bot yourself\n")
		return p.err
	}
	if err != nil {
		return err
	}
	if err := s.Install(cmd.Context(), binary); err != nil {
		return err
	}
	p.printf("Started devtrack bot with %s\n", s.Name())
	return p.err
}

// wantsBot reports whether cfg runs the bot: local mode with a Telegram output.
func wantsBot(cfg *config.Config) bool {
	return cfg.Pipeline.Mode == config.ModeLocal && outputOfType(cfg, "telegram") != nil
}

// removeBot removes the bot's service where this system can run one.
func removeBot(ctx context.Context, p *printer) error {
	s, err := newService(ctx)
	if errors.Is(err, scheduler.ErrUnsupported) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.Remove(ctx); err != nil {
		return err
	}
	p.printf("Removed devtrack bot from %s\n", s.Name())
	return nil
}

// outputOfType returns the first [[outputs]] section of type typ, or nil.
func outputOfType(cfg *config.Config, typ string) config.Section {
	for _, s := range cfg.Outputs {
		if s.String(config.KindOutput.Selector()) == typ {
			return s
		}
	}
	return nil
}

// runSelf runs devtrack with args and returns what it prints.
func runSelf(ctx context.Context, args []string) (string, error) {
	root := NewRootCmd("")
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	return out.String(), err
}

// weekFile returns this week's report file in the log repo of the config at path.
func weekFile(path string) (string, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return "", err
	}
	loc, err := cfg.Location()
	if err != nil {
		return "", err
	}
	dir, err := logrepo.Dir(cfg.LogRepo)
	if err != nil {
		return "", err
	}
	name, err := report.RenderFilename(cfg.Report.Filename, time.Now().In(loc))
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if errors.Is(err, fs.ErrNotExist) {
		return "No report for this week yet.", nil
	}
	return string(b), err
}
