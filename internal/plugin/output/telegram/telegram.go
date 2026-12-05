package telegram

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/flockyn/devtrack/internal/config"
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

// requestTimeout bounds each Bot API call, besides a long poll's wait.
const requestTimeout = 10 * time.Second

// Telegram sends the report to a chat through a bot.
type Telegram struct {
	api     string // base URL of the bot's API, with the token
	chatID  int64
	client  *http.Client
	offset  int           // the next update to read
	timeout time.Duration // bounds each call, besides a long poll's wait
}

// New makes a Telegram output from a valid [[outputs]] section.
func New(s config.Section) (*Telegram, error) {
	token, err := s.Secret("token").Resolve()
	if err != nil {
		return nil, fmt.Errorf("telegram token: %w", err)
	}
	base := strings.TrimSuffix(cmp.Or(s.String("base_url"), "https://api.telegram.org"), "/")
	return &Telegram{api: base + "/bot" + token, chatID: s.Int("chat_id"), client: &http.Client{}, timeout: requestTimeout}, nil
}

// Publish sends the day's section.
func (t *Telegram) Publish(ctx context.Context, r output.Report) error {
	return t.send(ctx, string(r.Section))
}

// send sends text in as many messages as Telegram's length limit needs.
func (t *Telegram) send(ctx context.Context, text string) error {
	for _, part := range split(text, maxLength) {
		if _, err := t.call(ctx, "sendMessage", map[string]any{"chat_id": t.chatID, "text": part}); err != nil {
			return err
		}
	}
	return nil
}

// maxLength is the most UTF-16 code units Telegram takes in one message.
const maxLength = 4096

// split cuts text into parts of at most limit UTF-16 code units, between
// lines, and within a line only when it is longer than limit.
func split(text string, limit int) []string {
	var parts []string
	var part strings.Builder
	size := 0
	flush := func() {
		if part.Len() > 0 {
			parts = append(parts, part.String())
			part.Reset()
			size = 0
		}
	}
	for _, line := range strings.SplitAfter(text, "\n") {
		n := length(line)
		if size+n > limit {
			flush()
		}
		for n > limit {
			head, tail := cut(line, limit)
			parts = append(parts, head)
			line, n = tail, length(tail)
		}
		part.WriteString(line)
		size += n
	}
	flush()
	return parts
}

// length returns the length of s in UTF-16 code units.
func length(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// cut splits s after its first limit UTF-16 code units.
func cut(s string, limit int) (string, string) {
	n := 0
	for i, r := range s {
		if n+utf16.RuneLen(r) > limit {
			return s[:i], s[i:]
		}
		n += utf16.RuneLen(r)
	}
	return s, ""
}

// call posts in as JSON to the Bot API method and returns its result.
func (t *Telegram) call(ctx context.Context, method string, in any) (json.RawMessage, error) {
	limit := t.timeout
	if method == "getUpdates" {
		limit += longPoll
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.api+"/"+method, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	var uerr *url.Error
	if errors.As(err, &uerr) {
		err = uerr.Err // its URL holds the token
	}
	if err != nil {
		return nil, fmt.Errorf("telegram %s: %w", method, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var r struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, fmt.Errorf("telegram %s: %w", method, err)
	}
	if !r.OK {
		return nil, fmt.Errorf("telegram %s: %s", method, r.Description)
	}
	return r.Result, nil
}

// longPoll is the longest a getUpdates call waits for an update.
const longPoll = 30 * time.Second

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
	raw, err := t.call(ctx, "sendMessage", map[string]any{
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
	for {
		var updates []update
		raw, err := t.call(ctx, "getUpdates", map[string]any{
			"offset": t.offset, "timeout": pollSeconds(ctx), "allowed_updates": []string{"callback_query"},
		})
		if err == nil {
			err = json.Unmarshal(raw, &updates)
		}
		if err != nil {
			return false, err
		}
		for _, u := range updates {
			t.offset = u.ID + 1
			q := u.CallbackQuery
			if q == nil || q.Message.ID != sent.ID {
				continue
			}
			_, err := t.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": q.ID})
			return q.Data == "keep", err
		}
	}
}

// update is a Bot API update; only button presses are asked for.
type update struct {
	ID            int `json:"update_id"`
	CallbackQuery *struct {
		ID      string `json:"id"`
		Data    string `json:"data"`
		Message struct {
			ID int `json:"message_id"`
		} `json:"message"`
	} `json:"callback_query"`
}

// pollSeconds returns how long a long poll may wait, in whole seconds: at
// most longPoll, and no longer than ctx has left, rounded up.
func pollSeconds(ctx context.Context) int {
	wait := longPoll
	if d, ok := ctx.Deadline(); ok {
		wait = min(wait, time.Until(d))
	}
	return int(max(0, (wait+time.Second-1)/time.Second))
}

// Alert sends text, which says what failed.
func (t *Telegram) Alert(ctx context.Context, text string) error {
	return t.send(ctx, text)
}
