package cron

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// marker ends DevTrack's own crontab line.
const marker = " # devtrack:daily"

// Crontab schedules the daily run with a line in the user's crontab.
type Crontab struct {
	Run   scheduler.Runner // runs crontab
	Local *time.Location   // the zone cron runs in; nil means time.Local
}

// Install adds the line, replacing an earlier one.
func (c Crontab) Install(ctx context.Context, s scheduler.Schedule) error {
	line, err := c.line(s)
	if err != nil {
		return err
	}
	lines, err := c.read(ctx)
	if err != nil {
		return err
	}
	return c.write(ctx, append(others(lines), line))
}

// line returns the crontab line that runs s, moved to the zone cron runs in.
func (c Crontab) line(s scheduler.Schedule) (string, error) {
	hour, minute, err := s.Clock()
	if err != nil {
		return "", err
	}
	local := c.Local
	if local == nil {
		local = time.Local
	}
	today := time.Now().In(s.Location)
	at := time.Date(today.Year(), today.Month(), today.Day(), hour, minute, 0, 0, s.Location)
	moved := at.In(local)
	shift := int(dateOf(moved).Sub(dateOf(at)).Hours() / 24)
	var days []int
	for _, d := range s.Weekdays() {
		days = append(days, (int(d)+shift+7)%7)
	}
	slices.Sort(days)
	list := make([]string, len(days))
	for i, d := range days {
		list[i] = strconv.Itoa(d)
	}
	return fmt.Sprintf("%d %d * * %s %s daily%s",
		moved.Minute(), moved.Hour(), strings.Join(list, ","), shellQuote(s.Binary), marker), nil
}

// dateOf returns t's calendar date as midnight UTC.
func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// read returns the crontab's lines, none when the user has no crontab yet.
func (c Crontab) read(ctx context.Context) ([]string, error) {
	out, err := c.Run.Run(ctx, scheduler.Command{Name: "crontab", Args: []string{"-l"}})
	if err != nil && strings.Contains(err.Error(), "no crontab for") {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}
	return strings.Split(strings.TrimRight(out, "\n"), "\n"), nil
}

func (c Crontab) write(ctx context.Context, lines []string) error {
	content := strings.Join(lines, "\n") + "\n"
	_, err := c.Run.Run(ctx, scheduler.Command{Name: "crontab", Args: []string{"-"}, Stdin: content})
	return err
}

// others returns the lines that are not DevTrack's.
func others(lines []string) []string {
	return slices.DeleteFunc(slices.Clone(lines), ours)
}

// ours reports whether line is DevTrack's.
func ours(line string) bool {
	return strings.HasSuffix(line, marker)
}

// shellQuote quotes s as one POSIX shell word, with cron's % escaped.
func shellQuote(s string) string {
	return "'" + strings.NewReplacer("'", `'\''`, "%", `\%`).Replace(s) + "'"
}

// Remove deletes the line; it leaves a crontab without it untouched.
func (c Crontab) Remove(ctx context.Context) error {
	lines, err := c.read(ctx)
	if err != nil {
		return err
	}
	kept := others(lines)
	if len(kept) == len(lines) {
		return nil
	}
	return c.write(ctx, kept)
}

// Installed reports whether the crontab has the line.
func (c Crontab) Installed(ctx context.Context) (bool, error) {
	lines, err := c.read(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(lines, ours), nil
}

// Name says where the run is registered.
func (Crontab) Name() string { return "the user's crontab" }

// Available reports whether the user's crontab can be read.
func (c Crontab) Available(ctx context.Context) bool {
	_, err := c.read(ctx)
	return err == nil
}
