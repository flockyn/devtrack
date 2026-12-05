package launchd

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"text/template"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// botLabel names the bot's agent.
const botLabel = "com.github.flockyn.devtrack.bot"

//go:embed bot.plist.tmpl
var botSource string

var botPlist = template.Must(template.New("bot.plist").Funcs(template.FuncMap{"xml": xmlEscape}).Parse(botSource))

// Bot keeps the bot running with a launchd user agent.
type Bot struct {
	Dir  string           // the LaunchAgents directory, such as ~/Library/LaunchAgents
	Logs string           // where the bot's output goes, the state directory
	UID  int              // the user whose gui domain loads the agent
	Run  scheduler.Runner // runs launchctl
}

// Plist returns the agent's property list for the bot run by binary.
func (b Bot) Plist(binary string) []byte {
	var out bytes.Buffer
	_ = botPlist.Execute(&out, struct{ Label, Binary, Logs string }{botLabel, binary, b.Logs})
	return out.Bytes()
}

// Install writes the plist and loads the agent, unloading an earlier one first.
func (b Bot) Install(ctx context.Context, binary string) error {
	for _, dir := range []string{b.Dir, b.Logs} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	if err := b.agent().unload(ctx); err != nil {
		return err
	}
	if err := os.WriteFile(b.path(), b.Plist(binary), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", b.path(), err)
	}
	return b.agent().launchctl(ctx, "bootstrap", b.agent().domain(), b.path())
}

// Remove unloads the agent and deletes its plist; it does nothing when there is none.
func (b Bot) Remove(ctx context.Context) error {
	if _, err := os.Stat(b.path()); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := b.agent().unload(ctx); err != nil {
		return err
	}
	if err := os.Remove(b.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", b.path(), err)
	}
	return nil
}

// agent returns the agent that loads and unloads the bot's label.
func (b Bot) agent() Agent { return Agent{UID: b.UID, Run: b.Run, label: botLabel} }

func (b Bot) path() string { return filepath.Join(b.Dir, botLabel+".plist") }

// Name says where the bot is registered.
func (Bot) Name() string { return "the launchd agent " + botLabel }
