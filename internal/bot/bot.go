package bot

import (
	"context"
	"strings"

	"github.com/flockyn/devtrack/internal/botapi"
)

// Command answers a command's argument with the text to reply.
type Command func(ctx context.Context, arg string) (string, error)

// Bot answers the commands sent to it in one chat.
type Bot struct {
	API      *botapi.Client
	ChatID   int64
	Commands map[string]Command // by name, without the slash
}

// Run long-polls for updates and answers them until ctx is done.
func (b *Bot) Run(ctx context.Context) error {
	offset := 0
	for {
		updates, err := b.API.Updates(ctx, offset, "message", "callback_query")
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		for _, u := range updates {
			offset = u.ID + 1
			if m := u.Message; m != nil && m.Chat.ID == b.ChatID {
				if err := b.command(ctx, m.Text); err != nil {
					return err
				}
			}
		}
	}
}

// command runs the command in text and sends its reply.
func (b *Bot) command(ctx context.Context, text string) error {
	name, arg, _ := strings.Cut(strings.TrimSpace(text), " ")
	run := b.Commands[strings.TrimPrefix(name, "/")]
	reply, err := run(ctx, strings.TrimSpace(arg))
	if err != nil {
		return err
	}
	return b.API.Send(ctx, b.ChatID, reply)
}
