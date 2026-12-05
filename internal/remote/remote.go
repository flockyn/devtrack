package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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
	return c.do(req, body, "webhook")
}

// do sends req signed over signed and fails on any status but 2xx.
func (c Client) do(req *http.Request, signed []byte, name string) error {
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
	return nil
}
