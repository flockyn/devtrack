package cli

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/bot"
	"github.com/flockyn/devtrack/internal/botapi"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/platform"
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
	s := telegramOutput(cfg)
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
			return runSelf(ctx, path, args, arg)
		}
	}
	b := &bot.Bot{
		API: botapi.New(token, s.String("base_url")), ChatID: s.Int("chat_id"), State: paths.State,
		Commands: map[string]bot.Command{
			"add": self("add", "--"), "status": self("status"), "today": self("report", "preview"),
		},
	}
	return b.Run(cmd.Context())
}

// telegramOutput returns the first Telegram output in cfg, or nil.
func telegramOutput(cfg *config.Config) config.Section {
	for _, s := range cfg.Outputs {
		if s.String(config.KindOutput.Selector()) == "telegram" {
			return s
		}
	}
	return nil
}

// runSelf runs devtrack with the config file and args, then arg when it is
// not empty, and returns what it prints.
func runSelf(ctx context.Context, config string, args []string, arg string) (string, error) {
	if arg != "" {
		args = append(args, arg)
	}
	root := NewRootCmd("")
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs(append([]string{"--" + configFlag + "=" + config}, args...))
	err := root.ExecuteContext(ctx)
	return out.String(), err
}
