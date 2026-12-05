package schtasks

import (
	"bytes"
	"context"
	_ "embed"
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
	if err := (Task{Dir: b.Dir, Run: b.Run}).register(ctx, botName, b.Definition(binary)); err != nil {
		return err
	}
	return runSchtasks(ctx, b.Run, "/Run", "/TN", botName)
}

// Remove stops the bot and deletes the task; it does nothing when there is none.
func (b Bot) Remove(ctx context.Context) error {
	installed, err := exists(ctx, b.Run, botName)
	if err != nil || !installed {
		return err
	}
	_ = runSchtasks(ctx, b.Run, "/End", "/TN", botName) // the bot may not be running
	return runSchtasks(ctx, b.Run, "/Delete", "/TN", botName, "/F")
}

// Name says where the bot is registered.
func (Bot) Name() string { return "the scheduled task " + botName }
