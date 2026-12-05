package telegram

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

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

// timeout bounds each Bot API call; it is longer than a long poll.
const timeout = time.Minute

// Telegram sends the report to a chat through a bot.
type Telegram struct {
	api    string // base URL of the bot's API, with the token
	chatID int64
	client *http.Client
}

// New makes a Telegram output from a valid [[outputs]] section.
func New(s config.Section) (*Telegram, error) {
	token, err := s.Secret("token").Resolve()
	if err != nil {
		return nil, fmt.Errorf("telegram token: %w", err)
	}
	base := strings.TrimSuffix(cmp.Or(s.String("base_url"), "https://api.telegram.org"), "/")
	return &Telegram{api: base + "/bot" + token, chatID: s.Int("chat_id"), client: &http.Client{Timeout: timeout}}, nil
}

// Publish sends the day's section.
func (t *Telegram) Publish(ctx context.Context, r output.Report) error {
	return t.call(ctx, "sendMessage", map[string]any{"chat_id": t.chatID, "text": string(r.Section)}, nil)
}

// call posts in as JSON to the Bot API method and decodes its result into
// out, unless out is nil.
func (t *Telegram) call(ctx context.Context, method string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.api+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("telegram %s: %w", method, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var r struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return fmt.Errorf("telegram %s: %w", method, err)
	}
	if !r.OK {
		return fmt.Errorf("telegram %s: %s", method, r.Description)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(r.Result, out)
}
