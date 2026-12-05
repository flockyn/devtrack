package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/flockyn/devtrack/internal/webhook"
)

// Version is the payload version, sent as "v".
const Version = 1

// timeout bounds each call to n8n.
const timeout = 30 * time.Second

// Payload is the body of the webhook call; see the package doc.
type Payload struct {
	Day    string       `json:"day"` // YYYY-MM-DD
	Events int          `json:"events"`
	Repos  []Repo       `json:"repos"`
	Lookup LookupStatus `json:"lookup"`
}

// Repo is a repo of the day, by alias, and its branches.
type Repo struct {
	Name     string   `json:"name"`
	Branches []string `json:"branches"`
}

// LookupStatus is how the lookup went: the changes found and the notes on
// hosts it skipped.
type LookupStatus struct {
	Changes int      `json:"changes"`
	Notes   []string `json:"notes"`
}

// Client calls the remote mode webhook, signing with Secret when set.
type Client struct {
	Webhook string
	Secret  string
}

// Notify posts p to the webhook and fails on any status but 2xx.
func (c Client) Notify(ctx context.Context, p Payload) error {
	body, err := json.Marshal(struct {
		V int `json:"v"`
		Payload
	}{Version, p})
	if err != nil {
		return fmt.Errorf("webhook: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Webhook, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("webhook: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, body, "webhook", nil)
}

// do sends req signed over signed, failing on any status but 2xx, and
// decodes a JSON reply into out when set.
func (c Client) do(req *http.Request, signed []byte, name string, out any) error {
	if c.Secret != "" {
		req.Header.Set(webhook.SignatureHeader, webhook.Sign(c.Secret, signed))
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s: %s", name, resp.Status)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Decisions polls the decision endpoint for whether to keep waiting for a
// VPN host on Day; it is an output.Asker.
type Decisions struct {
	Client
	URL   string
	Day   time.Time
	Every time.Duration
}

// KeepWaiting polls every Every until the answer is skip, or until ctx is
// done; keep, no answer and failed polls all keep waiting.
func (d Decisions) KeepWaiting(ctx context.Context, _ string) (bool, error) {
	for {
		if d.skip(ctx) {
			return false, nil
		}
		select {
		case <-time.After(d.Every):
		case <-ctx.Done():
			return true, ctx.Err()
		}
	}
}

// skip polls the decision endpoint once and reports whether it says skip.
func (d Decisions) skip(ctx context.Context) bool {
	q := url.Values{"date": {d.Day.Format(time.DateOnly)}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL+"?"+q, nil)
	if err != nil {
		return false
	}
	var answer struct {
		Decision string `json:"decision"`
	}
	return d.do(req, []byte(q), "decision", &answer) == nil && answer.Decision == "skip"
}
