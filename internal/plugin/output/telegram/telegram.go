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
	return t.send(ctx, string(r.Section))
}

// send sends text in as many messages as Telegram's length limit needs.
func (t *Telegram) send(ctx context.Context, text string) error {
	for _, part := range split(text, maxLength) {
		if err := t.call(ctx, "sendMessage", map[string]any{"chat_id": t.chatID, "text": part}, nil); err != nil {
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
	var uerr *url.Error
	if errors.As(err, &uerr) {
		err = uerr.Err // its URL holds the token
	}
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
