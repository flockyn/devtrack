package botapi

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
)

// RequestTimeout bounds each call, besides a long poll's wait.
const RequestTimeout = 10 * time.Second

// DefaultBaseURL is Telegram's Bot API, used when no base URL is given.
const DefaultBaseURL = "https://api.telegram.org"

// LongPoll is the longest a getUpdates call waits for an update.
const LongPoll = 30 * time.Second

// Client calls the Bot API for one bot.
type Client struct {
	Timeout time.Duration // bounds each call, besides a long poll's wait

	api  string // base URL of the bot's API, with the token
	http *http.Client
}

// New makes a client for the bot with token, at base, or at Telegram's API
// when base is empty.
func New(token, base string) *Client {
	base = strings.TrimSuffix(cmp.Or(base, DefaultBaseURL), "/")
	return &Client{Timeout: RequestTimeout, api: base + "/bot" + token, http: &http.Client{}}
}

// Call posts in as JSON to the Bot API method and returns its result.
func (c *Client) Call(ctx context.Context, method string, in any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	return c.post(ctx, method, in)
}

// post is Call without its time limit.
func (c *Client) post(ctx context.Context, method string, in any) (json.RawMessage, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api+"/"+method, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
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

// Send sends text to chat in as many messages as Telegram's length limit needs.
func (c *Client) Send(ctx context.Context, chat int64, text string) error {
	for _, part := range split(text, maxLength) {
		if _, err := c.Call(ctx, "sendMessage", map[string]any{"chat_id": chat, "text": part}); err != nil {
			return err
		}
	}
	return nil
}

// Update is a Bot API update: a message or a button press.
type Update struct {
	ID            int            `json:"update_id"`
	Message       *Message       `json:"message"`
	CallbackQuery *CallbackQuery `json:"callback_query"`
}

// Message is a message in a chat.
type Message struct {
	ID   int    `json:"message_id"`
	Text string `json:"text"`
	Chat struct {
		ID int64 `json:"id"`
	} `json:"chat"`
}

// CallbackQuery is a press of an inline keyboard button on Message.
type CallbackQuery struct {
	ID      string  `json:"id"`
	Data    string  `json:"data"`
	Message Message `json:"message"`
}

// Updates long-polls getUpdates for the updates from offset on, of the
// allowed kinds, waiting at most LongPoll and no longer than ctx has left.
func (c *Client) Updates(ctx context.Context, offset int, allowed ...string) ([]Update, error) {
	var updates []Update
	wait := pollSeconds(ctx)
	ctx, cancel := context.WithTimeout(ctx, c.Timeout+LongPoll)
	defer cancel()
	raw, err := c.post(ctx, "getUpdates", map[string]any{"offset": offset, "timeout": wait, "allowed_updates": allowed})
	if err == nil {
		err = json.Unmarshal(raw, &updates)
	}
	return updates, err
}

// pollSeconds returns how long a long poll may wait, in whole seconds: at
// most LongPoll, and no longer than ctx has left, rounded up.
func pollSeconds(ctx context.Context) int {
	wait := LongPoll
	if d, ok := ctx.Deadline(); ok {
		wait = min(wait, time.Until(d))
	}
	return int(max(0, (wait+time.Second-1)/time.Second))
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
