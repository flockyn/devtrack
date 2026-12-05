package telegram

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/flockyn/devtrack/internal/bot"
	"github.com/flockyn/devtrack/internal/botapi"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/output"
)

// init registers the plugin under the built-in telegram spec, so config
// validation stays the same.
func init() {
	spec, ok := config.Lookup(config.KindOutput, "telegram")
	if !ok {
		panic("telegram: no built-in config spec")
	}
	plugin.Register(config.KindOutput, "telegram", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// Telegram sends the report to a chat through a bot.
type Telegram struct {
	api    *botapi.Client
	chatID int64
	offset int    // the next update to read
	state  string // the state dir, where a running bot hands on presses
}

// New makes a Telegram output from a valid [[outputs]] section.
func New(s config.Section) (*Telegram, error) {
	token, err := s.Secret("token").Resolve()
	if err != nil {
		return nil, fmt.Errorf("telegram token: %w", err)
	}
	t := &Telegram{api: botapi.New(token, s.String("base_url")), chatID: s.Int("chat_id")}
	if paths, err := platform.DefaultPaths(); err == nil {
		t.state = paths.State
	}
	return t, nil
}

// Publish sends the day's section.
func (t *Telegram) Publish(ctx context.Context, r output.Report) error {
	return t.api.Send(ctx, t.chatID, string(r.Section))
}

// KeepWaiting asks whether to keep waiting for the unreachable host called
// name, with Keep waiting and Skip buttons, and waits for a press until ctx
// is done.
func (t *Telegram) KeepWaiting(ctx context.Context, name string) (bool, error) {
	until := ""
	if d, ok := ctx.Deadline(); ok {
		until = " until " + d.Format("15:04")
	}
	var sent struct {
		ID int `json:"message_id"`
	}
	raw, err := t.api.Call(ctx, "sendMessage", map[string]any{
		"chat_id": t.chatID,
		"text":    fmt.Sprintf("%s is not reachable. Connect the VPN and keep waiting%s, or skip its lookup.", name, until),
		"reply_markup": map[string]any{"inline_keyboard": [][]map[string]string{{
			{"text": "Keep waiting", "callback_data": "keep"}, {"text": "Skip", "callback_data": "skip"},
		}}},
	})
	if err == nil {
		err = json.Unmarshal(raw, &sent)
	}
	if err != nil {
		return false, err
	}
	if t.state != "" && bot.Running(t.state) {
		data, err := bot.WaitAnswer(ctx, t.state, sent.ID)
		return data == "keep", err
	}
	for {
		updates, err := t.api.Updates(ctx, t.offset, "callback_query")
		if err != nil {
			return false, err
		}
		for _, u := range updates {
			t.offset = u.ID + 1
			q := u.CallbackQuery
			if q == nil || q.Message.ID != sent.ID {
				continue
			}
			_, err := t.api.Call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": q.ID})
			return q.Data == "keep", err
		}
	}
}

// Alert sends text, which says what failed.
func (t *Telegram) Alert(ctx context.Context, text string) error {
	return t.api.Send(ctx, t.chatID, text)
}

// Archive sends a summary of a year's archive.
func (t *Telegram) Archive(ctx context.Context, a output.Archive) error {
	return t.api.Send(ctx, t.chatID, fmt.Sprintf("Archived %d: %d files in %s in the log repo.", a.Year, a.Files, a.Path))
}
