package n8n_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/webhook"
	"github.com/flockyn/devtrack/test/fixtures"
)

const secret = "s3cret"

// header is the signature header as n8n hands it on: lower case.
var header = strings.ToLower(webhook.SignatureHeader)

// config is the Config node's output for the tests.
func config(dir string) map[string]any {
	return map[string]any{
		"secret": secret, "githubSecret": githubSecret, "logRepo": dir, "timezone": "Asia/Jakarta", "chatId": "1001",
		"dailyUrl":  "https://n8n.example.com/webhook/devtrack/daily",
		"lockEvery": 0.1, "lockWait": 10, "lockStale": 1200,
	}
}

// signedPost is the Config node's output for a POST with body and signature sig.
func signedPost(body, sig string) codeRun {
	headers := map[string]any{"content-type": "application/json"}
	if sig != "" {
		headers[header] = sig
	}
	return codeRun{
		Items:  []map[string]any{{"headers": headers, "config": config("")}},
		Binary: []map[string][]byte{{"data": []byte(body)}},
	}
}

func TestBodySignatureIsChecked(t *testing.T) {
	t.Parallel()
	body := `{"v":1,"day":"2026-03-02","events":5,"repos":[],"lookup":{"changes":0,"notes":[]}}`
	v1 := strings.TrimSpace(string(fixtures.V1(t, "payload.json")))
	extra := strings.Replace(body, `"v":1,`, `"v":1,"later":true,`, 1)
	cases := []struct {
		name   string
		in     codeRun
		status float64
	}{
		{"signed", signedPost(body, webhook.Sign(secret, []byte(body))), 200},
		{"other secret", signedPost(body, webhook.Sign("other", []byte(body))), 401},
		{"no header", signedPost(body, ""), 401},
		{"changed body", signedPost(strings.Replace(body, "5", "6", 1), webhook.Sign(secret, []byte(body))), 401},
		{"no secret set", func() codeRun {
			in := signedPost(body, webhook.Sign("", []byte(body)))
			in.Items[0]["config"] = map[string]any{"secret": ""}
			return in
		}(), 401},
		{"v1 fixture", signedPost(v1, webhook.Sign(secret, []byte(v1))), 200},
		{"unknown field", signedPost(extra, webhook.Sign(secret, []byte(extra))), 200},
		{"not a v1 payload", signedPost(`{"v":2}`, webhook.Sign(secret, []byte(`{"v":2}`))), 400},
	}
	for _, file := range []string{dailyFile, decisionFile} {
		w := load(t, file)
		for _, c := range cases {
			t.Run(file+"/"+c.name, func(t *testing.T) {
				t.Parallel()
				res := runCode(t, w, "Check signature", c.in)
				require.Len(t, res.Out, 1)
				assert.Equal(t, c.status, res.Out[0]["status"])
				if c.status == 200 {
					assert.Equal(t, "2026-03-02", res.Out[0]["payload"].(map[string]any)["day"])
				}
			})
		}
	}
}

func TestPollSignatureIsChecked(t *testing.T) {
	t.Parallel()
	w := load(t, decisionFile)
	poll := func(date, sig string) codeRun {
		return codeRun{Items: []map[string]any{{
			"headers": map[string]any{header: sig},
			"query":   map[string]any{"date": date},
			"config":  config(""),
		}}}
	}
	cases := []struct {
		name   string
		in     codeRun
		status float64
	}{
		{"signed", poll("2026-03-02", webhook.Sign(secret, []byte("date=2026-03-02"))), 200},
		{"other date", poll("2026-03-03", webhook.Sign(secret, []byte("date=2026-03-02"))), 401},
		{"other secret", poll("2026-03-02", webhook.Sign("other", []byte("date=2026-03-02"))), 401},
		{"bad date", poll("tomorrow", webhook.Sign(secret, []byte("date=tomorrow"))), 400},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			res := runCode(t, w, "Check poll signature", c.in)
			require.Len(t, res.Out, 1)
			assert.Equal(t, c.status, res.Out[0]["status"])
		})
	}
}

func TestRequestsAreCheckedBeforeAnswering(t *testing.T) {
	t.Parallel()
	for file, flows := range map[string]map[string]string{
		dailyFile:    {http.MethodPost: "Check signature"},
		decisionFile: {http.MethodPost: "Check signature", http.MethodGet: "Check poll signature"},
		githubFile:   {http.MethodPost: "Check GitHub signature"},
	} {
		w := load(t, file)
		for method, check := range flows {
			hook, _ := w.webhook(t, method)
			cfg := w.next(hook.Name, 0)
			require.Len(t, cfg, 1, "%s %s", file, method)
			assert.Equal(t, "n8n-nodes-base.set", w.node(t, cfg[0]).Type)
			assert.Equal(t, []string{check}, w.next(cfg[0], 0), "%s %s", file, method)
		}
	}
}
