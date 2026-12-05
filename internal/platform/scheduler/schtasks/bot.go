package schtasks

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"text/template"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// botName names the bot's scheduled task.
const botName = "devtrack-bot"

//go:embed bot.xml.tmpl
var botSource string

var botDefinition = template.Must(template.New("bot.xml").Funcs(template.FuncMap{"xml": xmlEscape}).Parse(botSource))

// Bot keeps the bot running with a Windows scheduled task.
type Bot struct {
	Dir  string           // where the definition is written for schtasks, the state directory
	User string           // the user whose logon starts the bot, such as PC\you
	Run  scheduler.Runner // runs schtasks
}

// Definition returns the task's XML for the bot run by binary.
func (b Bot) Definition(binary string) []byte {
	var out bytes.Buffer
	_ = botDefinition.Execute(&out, struct{ Binary, User string }{binary, b.User})
	return out.Bytes()
}

// Install creates the task, replacing an earlier one, and starts the bot.
func (b Bot) Install(ctx context.Context, binary string) error {
	if err := os.MkdirAll(b.Dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", b.Dir, err)
	}
	path := filepath.Join(b.Dir, botName+".xml")
	if err := os.WriteFile(path, utf16LE(b.Definition(binary)), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(path) }()
	t := Task{Run: b.Run}
	if err := t.schtasks(ctx, "/Create", "/XML", path, "/TN", botName, "/F"); err != nil {
		return err
	}
	return t.schtasks(ctx, "/Run", "/TN", botName)
}

// Remove stops the bot and deletes the task; it does nothing when there is none.
func (b Bot) Remove(ctx context.Context) error {
	t := Task{Run: b.Run}
	installed, err := t.installed(ctx, botName)
	if err != nil || !installed {
		return err
	}
	_ = t.schtasks(ctx, "/End", "/TN", botName) // the bot may not be running
	return t.schtasks(ctx, "/Delete", "/TN", botName, "/F")
}

// Name says where the bot is registered.
func (Bot) Name() string { return "the scheduled task " + botName }
