package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/output"
	hook "github.com/flockyn/devtrack/internal/webhook"
)

// init registers the output under the built-in webhook spec, so config
// validation stays the same.
func init() {
	spec, ok := config.Lookup(config.KindOutput, "webhook")
	if !ok {
		panic("webhook: no built-in config spec")
	}
	plugin.Register(config.KindOutput, "webhook", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// Timeout bounds each post.
const Timeout = 30 * time.Second

// Output posts the report to a webhook.
type Output struct {
	url    string
	secret string
	client *http.Client
}

// New makes an output from a valid [[outputs]] section.
func New(s config.Section) (*Output, error) {
	secret, err := s.Secret("secret").Resolve()
	if err != nil {
		return nil, fmt.Errorf("webhook secret: %w", err)
	}
	return &Output{url: s.String("url"), secret: secret, client: &http.Client{Timeout: Timeout}}, nil
}

// payload is the JSON body of the post.
type payload struct {
	Day     string `json:"day"`
	Path    string `json:"path"`
	Section string `json:"section"`
	Content string `json:"content"`
}

// Publish posts the report; without one it does nothing.
func (o *Output) Publish(ctx context.Context, r output.Report) error {
	if r.Path == "" {
		return nil
	}
	body, err := json.Marshal(payload{
		Day: r.Day.Format(time.DateOnly), Path: r.Path, Section: string(r.Section), Content: string(r.Content),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if o.secret != "" {
		req.Header.Set(hook.SignatureHeader, hook.Sign(o.secret, body))
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("webhook: %s", resp.Status)
	}
	return nil
}
