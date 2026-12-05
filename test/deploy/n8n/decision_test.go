package n8n_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// poll runs Decide for a checked poll of date with state.
func poll(t *testing.T, w workflow, date string, state map[string]any) codeResult {
	t.Helper()
	res := runCode(t, w, "Decide", codeRun{Items: []map[string]any{{"status": 200, "date": date}}, StaticData: state})
	require.Len(t, res.Out, 1)
	return res
}

// record runs Record answer for a checked answer with state.
func record(t *testing.T, w workflow, day, decision string, state map[string]any) codeResult {
	t.Helper()
	res := runCode(t, w, "Record answer", codeRun{
		Items:      []map[string]any{{"status": 200, "payload": map[string]any{"v": 1, "day": day, "decision": decision}}},
		StaticData: state,
	})
	require.Len(t, res.Out, 1)
	return res
}

func TestDecisionAsksOnceAndServesTheAnswer(t *testing.T) {
	t.Parallel()
	w := load(t, decisionFile)
	nodeJS(t)
	first := poll(t, w, "2026-03-02", map[string]any{})
	assert.Equal(t, map[string]any{"decision": ""}, first.Out[0]["reply"])
	assert.Equal(t, true, first.Out[0]["ask"], "the first poll sends the question")

	again := poll(t, w, "2026-03-02", first.StaticData)
	assert.Equal(t, false, again.Out[0]["ask"], "later polls do not ask again")
	assert.Equal(t, map[string]any{"decision": ""}, again.Out[0]["reply"])

	kept := record(t, w, "2026-03-02", "keep", again.StaticData)
	assert.Equal(t, float64(200), kept.Out[0]["status"])
	assert.Equal(t, map[string]any{"decision": "keep"}, poll(t, w, "2026-03-02", kept.StaticData).Out[0]["reply"])

	skipped := record(t, w, "2026-03-02", "skip", kept.StaticData)
	after := poll(t, w, "2026-03-02", skipped.StaticData)
	assert.Equal(t, map[string]any{"decision": "skip"}, after.Out[0]["reply"])
	assert.Equal(t, false, after.Out[0]["ask"])
	assert.Equal(t, true, poll(t, w, "2026-03-03", skipped.StaticData).Out[0]["ask"], "another day asks again")
}

func TestDecisionRefusesUnknownAnswers(t *testing.T) {
	t.Parallel()
	w := load(t, decisionFile)
	nodeJS(t)
	res := record(t, w, "2026-03-02", "later", map[string]any{})
	assert.Equal(t, float64(400), res.Out[0]["status"])
	assert.Equal(t, map[string]any{"decision": ""}, poll(t, w, "2026-03-02", res.StaticData).Out[0]["reply"])
}

func TestDecisionPassesRejectedRequestsOn(t *testing.T) {
	t.Parallel()
	w := load(t, decisionFile)
	nodeJS(t)
	for _, name := range []string{"Decide", "Record answer"} {
		in := map[string]any{"status": float64(401), "reply": map[string]any{"error": "bad signature"}}
		res := runCode(t, w, name, codeRun{Items: []map[string]any{in}})
		require.Len(t, res.Out, 1)
		assert.Equal(t, in, res.Out[0], name)
		assert.Empty(t, res.StaticData, name)
	}
}

func TestDecisionForgetsOldDays(t *testing.T) {
	t.Parallel()
	w := load(t, decisionFile)
	nodeJS(t)
	state := map[string]any{}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 40 {
		state = poll(t, w, start.AddDate(0, 0, i).Format(time.DateOnly), state).StaticData
	}
	assert.Len(t, state["decisions"], 31)
}

func TestDecisionSendsTheQuestionWithButtons(t *testing.T) {
	t.Parallel()
	w := load(t, decisionFile)
	assert.Equal(t, []string{"Decide"}, w.next("Check poll signature", 0))
	assert.Equal(t, []string{"Answer poll"}, w.next("Decide", 0))
	assert.Equal(t, []string{"Ask?"}, w.next("Answer poll", 0))
	assert.Equal(t, []string{"Ask about the VPN"}, w.next("Ask?", 0))
	assert.Equal(t, []string{"Record answer"}, w.next("Check signature", 0))
	assert.Equal(t, []string{"Answer"}, w.next("Record answer", 0))

	ask := w.node(t, "Ask about the VPN")
	assert.Equal(t, "n8n-nodes-base.telegram", ask.Type)
	assert.Equal(t, "inlineKeyboard", ask.Parameters["replyMarkup"])
	var data []string
	rows := ask.Parameters["inlineKeyboard"].(map[string]any)["rows"].([]any)
	for _, r := range rows {
		for _, b := range r.(map[string]any)["row"].(map[string]any)["buttons"].([]any) {
			data = append(data, b.(map[string]any)["additionalFields"].(map[string]any)["callback_data"].(string))
		}
	}
	assert.Equal(t, []string{"=keep:{{ $json.date }}", "=skip:{{ $json.date }}"}, data)
}
