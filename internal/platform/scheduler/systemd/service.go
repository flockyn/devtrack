package systemd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// botName is the bot's unit file name.
const botName = "devtrack-bot.service"

// Service keeps the bot running with a systemd user service.
type Service struct {
	Dir string           // the user unit directory, such as ~/.config/systemd/user
	Run scheduler.Runner // runs systemctl
}

// Install writes the unit, enables it and (re)starts the bot.
func (s Service) Install(ctx context.Context, binary string) error {
	unit, err := render("bot.service.tmpl", struct{ Binary string }{execQuote(binary)})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return fmt.Errorf("create unit directory: %w", err)
	}
	if err := os.WriteFile(s.path(), unit, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", botName, err)
	}
	t := Timer{Run: s.Run}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", botName}, {"restart", botName}} {
		if err := t.systemctl(ctx, args...); err != nil {
			return err
		}
	}
	return nil
}

func (s Service) path() string { return filepath.Join(s.Dir, botName) }

// Remove stops and disables the bot and deletes the unit; it does nothing
// when there is none.
func (s Service) Remove(ctx context.Context) error {
	if _, err := os.Stat(s.path()); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	t := Timer{Run: s.Run}
	if err := t.systemctl(ctx, "disable", "--now", botName); err != nil {
		return err
	}
	if err := os.Remove(s.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", botName, err)
	}
	return t.systemctl(ctx, "daemon-reload")
}

// Name says where the bot is registered.
func (Service) Name() string { return "the systemd user service " + botName }
