package bot

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/botapi"
	"github.com/flockyn/devtrack/internal/platform"
)

// Command answers a command's argument with the text to reply.
type Command func(ctx context.Context, arg string) (string, error)

// Bot answers the commands sent to it in one chat.
type Bot struct {
	API      *botapi.Client
	ChatID   int64
	State    string             // the state dir, where button presses are handed on
	Commands map[string]Command // by name, without the slash
}

// Run long-polls for updates and answers them until ctx is done.
func (b *Bot) Run(ctx context.Context) error {
	if err := os.MkdirAll(b.State, 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	l, err := platform.TryLock(filepath.Join(b.State, LockFileName))
	if errors.Is(err, platform.ErrLocked) {
		return ErrRunning
	}
	if err != nil {
		return err
	}
	defer func() { _ = l.Close() }()
	r, err := platform.Lock(ctx, filepath.Join(b.State, RunningFileName))
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	defer func() { _ = r.Close() }()
	if ctx.Err() != nil {
		return nil
	}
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
			var err error
			if m := u.Message; m != nil && m.Chat.ID == b.ChatID {
				err = b.command(ctx, m.Text)
			}
			if q := u.CallbackQuery; q != nil && q.Message.Chat.ID == b.ChatID {
				err = b.press(ctx, q)
			}
			if ctx.Err() != nil {
				return nil
			}
			if err != nil {
				return err
			}
		}
	}
}

// command runs the command in text and sends its reply.
func (b *Bot) command(ctx context.Context, text string) error {
	name, arg, _ := strings.Cut(strings.TrimSpace(text), " ")
	run, ok := b.Commands[strings.TrimPrefix(name, "/")]
	if !ok || !strings.HasPrefix(name, "/") {
		return b.API.Send(ctx, b.ChatID, b.help())
	}
	reply, err := run(ctx, strings.TrimSpace(arg))
	if err != nil {
		reply = "Failed: " + err.Error()
	}
	if strings.TrimSpace(reply) == "" {
		reply = "Nothing to show."
	}
	return b.API.Send(ctx, b.ChatID, reply)
}

// help lists the commands.
func (b *Bot) help() string {
	names := slices.Sorted(maps.Keys(b.Commands))
	for i, n := range names {
		names[i] = "/" + n
	}
	return "Commands: " + strings.Join(names, ", ")
}

// press hands on the button press q to the run that asked, then answers it.
func (b *Bot) press(ctx context.Context, q *botapi.CallbackQuery) error {
	dir := filepath.Join(b.State, answersDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create answers dir: %w", err)
	}
	path := filepath.Join(dir, strconv.Itoa(q.Message.ID))
	if err := os.WriteFile(path+".tmp", []byte(q.Data), 0o600); err != nil {
		return fmt.Errorf("write answer: %w", err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return fmt.Errorf("write answer: %w", err)
	}
	_, err := b.API.Call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": q.ID})
	return err
}

// answersDir is the dir in the state dir that holds button presses, one file
// per message, named by its id.
const answersDir = "answers"

// answerPoll is how often WaitAnswer looks for the answer.
const answerPoll = 250 * time.Millisecond

// WaitAnswer waits until the bot hands on a press of a button on the message
// with id, and returns the button's data.
func WaitAnswer(ctx context.Context, state string, id int) (string, error) {
	path := filepath.Join(state, answersDir, strconv.Itoa(id))
	tick := time.NewTicker(answerPoll)
	defer tick.Stop()
	for {
		b, err := os.ReadFile(path)
		if err == nil {
			return string(b), os.Remove(path)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("read answer: %w", err)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-tick.C:
		}
	}
}

// ErrRunning is returned by Run while another bot runs with the same state dir.
var ErrRunning = errors.New("another bot is running")

// LockFileName is the file in the state dir that keeps a second bot out.
const LockFileName = "bot.lock"

// RunningFileName is the file in the state dir that a running bot holds and
// Running probes, so that a probe never keeps a starting bot out.
const RunningFileName = "bot.running"

// Running reports whether a bot runs with the state dir.
func Running(state string) bool {
	l, err := platform.TryLockShared(filepath.Join(state, RunningFileName))
	if err != nil {
		return errors.Is(err, platform.ErrLocked)
	}
	_ = l.Close()
	return false
}
