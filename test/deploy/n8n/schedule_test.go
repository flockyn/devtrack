package n8n_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/webhook"
)

// onceADay runs the daily workflow's Once a day node on payload with state.
func onceADay(t *testing.T, w workflow, payload, state map[string]any) codeResult {
	t.Helper()
	return runCode(t, w, "Once a day", codeRun{
		Items:      []map[string]any{{"status": 200, "payload": payload}},
		StaticData: state,
	})
}

func TestFallbackRunsOnlyWithoutAWebhookThatDay(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	state := map[string]any{}
	webhookCall := map[string]any{"v": 1, "day": "2026-03-02", "events": 5}
	fallback := map[string]any{"v": 1, "day": "2026-03-02", "fallback": true}
	rerun := map[string]any{"v": 1, "day": "2026-03-02", "rerun": true}

	res := onceADay(t, w, fallback, state)
	assert.Len(t, res.Out, 1, "a fallback runs when no webhook came")
	assert.Equal(t, true, res.Out[0]["fallback"])

	res = onceADay(t, w, webhookCall, map[string]any{})
	require.Len(t, res.Out, 1)
	assert.Equal(t, "2026-03-02", res.Out[0]["day"])
	assert.Equal(t, false, res.Out[0]["fallback"])
	state = res.StaticData

	assert.Empty(t, onceADay(t, w, fallback, state).Out, "no fallback after the webhook")
	assert.Len(t, onceADay(t, w, webhookCall, state).Out, 1, "devtrack daily may run again")
	assert.Len(t, onceADay(t, w, rerun, state).Out, 1, "/today always runs")
	other := map[string]any{"v": 1, "day": "2026-03-03", "fallback": true}
	assert.Len(t, onceADay(t, w, other, state).Out, 1, "the webhook of another day does not count")
}

func TestOnceADayRunsACaughtUpEarlierDayAgain(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	earlier := map[string]any{"v": 1, "day": "2026-03-02", "events": 5}
	state := onceADay(t, w, earlier, map[string]any{}).StaticData
	state = onceADay(t, w, map[string]any{"v": 1, "day": "2026-03-03", "events": 2}, state).StaticData

	res := onceADay(t, w, map[string]any{"v": 1, "day": "2026-03-02", "events": 6}, state)

	require.Len(t, res.Out, 1, "the next day's run catches the earlier day up")
	assert.Equal(t, map[string]any{"day": "2026-03-02", "fallback": false, "rerun": false}, res.Out[0])
}

func TestOnceADayForgetsOldDays(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	state := map[string]any{"webhooks": monthOfDays(true)}
	days := onceADay(t, w, map[string]any{"v": 1, "day": "2026-02-01"}, state).StaticData["webhooks"]
	assert.Len(t, days, 31)
	assert.Contains(t, days, "2026-02-01")
	assert.NotContains(t, days, "2026-01-01")
}

// monthOfDays maps each day of January 2026 to v.
func monthOfDays(v any) map[string]any {
	out := map[string]any{}
	for d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); d.Month() == time.January; d = d.AddDate(0, 0, 1) {
		out[d.Format(time.DateOnly)] = v
	}
	return out
}

// signRequest runs the Sign request node of w with in at the time now.
func signRequest(t *testing.T, w workflow, in map[string]any, now string) map[string]any {
	t.Helper()
	res := runCode(t, w, "Sign request", codeRun{Items: []map[string]any{in}, Nodes: withConfig(""), Now: now})
	require.Len(t, res.Out, 1)
	return res.Out[0]
}

func TestFallbackPostsASignedRunForToday(t *testing.T) {
	t.Parallel()
	w := load(t, fallbackFile)
	// 01:30 on 2 December in the configured zone.
	out := signRequest(t, w, map[string]any{"request": map[string]any{"fallback": true}}, "2026-12-01T18:30:00Z")

	body, _ := out["body"].(string)
	assert.Equal(t, webhook.Sign(secret, []byte(body)), out["signature"])
	assert.Equal(t, `{"v":1,"day":"2026-12-02","fallback":true}`, body)
	assert.Equal(t, "https://n8n.example.com/webhook/devtrack/daily", out["url"])

	check := runCode(t, load(t, dailyFile), "Check signature", signedPost(body, out["signature"].(string)))
	assert.Equal(t, float64(200), check.Out[0]["status"], "the daily workflow accepts it")
}

func TestFallbackRunsOnASchedule(t *testing.T) {
	t.Parallel()
	w := load(t, fallbackFile)
	triggers := w.ofType("n8n-nodes-base.scheduleTrigger")
	require.Len(t, triggers, 1)
	rule, _ := triggers[0].Parameters["rule"].(map[string]any)
	intervals, _ := rule["interval"].([]any)
	require.Len(t, intervals, 1)
	assert.Equal(t, map[string]any{"field": "cronExpression", "expression": "0 20 * * 1-5"}, intervals[0])
	assert.Equal(t, []string{"Config"}, w.next(triggers[0].Name, 0))
	assert.Equal(t, []string{"Sign request"}, w.next("Config", 0))
	assert.Equal(t, []string{"Run the daily summary"}, w.next("Sign request", 0))
	assertSignedPost(t, w.node(t, "Run the daily summary"))
}

// assertSignedPost checks that n posts Sign request's body and signature.
func assertSignedPost(t *testing.T, n node) {
	t.Helper()
	assert.Equal(t, "n8n-nodes-base.httpRequest", n.Type)
	p := n.Parameters
	assert.Equal(t, http.MethodPost, p["method"])
	assert.Equal(t, "={{ $json.url }}", p["url"])
	assert.Equal(t, "raw", p["contentType"])
	assert.Equal(t, "application/json", p["rawContentType"])
	assert.Equal(t, "={{ $json.body }}", p["body"])
	params, _ := p["headerParameters"].(map[string]any)["parameters"].([]any)
	require.Len(t, params, 1)
	assert.Equal(t, map[string]any{"name": webhook.SignatureHeader, "value": "={{ $json.signature }}"}, params[0])
}

func TestDailyRunsAcceptedCallsOnce(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	assert.Equal(t, []string{"Accepted?"}, w.next("Answer", 0))
	assert.Equal(t, []string{"Once a day"}, w.next("Accepted?", 0))
	assert.Equal(t, []string{"Take lock"}, w.next("Once a day", 0))
	assert.Equal(t, []string{"Load day"}, w.next("Pull log repo", 0))
	assert.Contains(t, w.node(t, "Pull log repo").Parameters["command"], "git pull")
}
