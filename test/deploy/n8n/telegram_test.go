package n8n_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/report"
)

// chat is the configured chat id, as Telegram sends it.
const chat = 1001

// addPrompt is the bot's question after a bare /add.
const addPrompt = "What should I add to today's log?"

func update(chatID float64, text string) map[string]any {
	return map[string]any{"update_id": 1, "message": map[string]any{
		"message_id": 7, "date": 1796116542, "chat": map[string]any{"id": chatID}, "text": text,
	}}
}

// replyTo is a message of chatID that replies to a message with text from a
// bot or a person.
func replyTo(chatID float64, text string, bot bool, to string) map[string]any {
	u := update(chatID, text)
	u["message"].(map[string]any)["reply_to_message"] = map[string]any{
		"message_id": 6, "date": 1796116500, "chat": map[string]any{"id": chatID},
		"from": map[string]any{"id": 42, "is_bot": bot}, "text": to,
	}
	return u
}

func press(chatID float64, data string) map[string]any {
	return map[string]any{"update_id": 2, "callback_query": map[string]any{
		"id": "cb1", "data": data, "message": map[string]any{"message_id": 9, "chat": map[string]any{"id": chatID}},
	}}
}

// route runs the Route node on a Telegram update.
func route(t *testing.T, w workflow, u map[string]any) []map[string]any {
	t.Helper()
	u["config"] = config("")
	return runCode(t, w, "Route", codeRun{Items: []map[string]any{u}}).Out
}

func TestTelegramRoutesCommandsOfTheConfiguredChat(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	help := "Commands: /add, /status, /today, /week"
	cases := []struct {
		name   string
		update map[string]any
		want   map[string]any // nil: ignored
	}{
		{"add", update(chat, "/add @ Standup 10:00-10:15"),
			map[string]any{"command": "add", "arg": "@ Standup 10:00-10:15", "date": float64(1796116542)}},
		{"add to the bot by name", update(chat, "/add@devtrack_bot Review"),
			map[string]any{"command": "add", "arg": "Review", "date": float64(1796116542)}},
		{"bare add", update(chat, "/add"), map[string]any{"command": "ask", "reply": addPrompt}},
		{"add with only spaces", update(chat, "/add   "), map[string]any{"command": "ask", "reply": addPrompt}},
		{"bare add to the bot by name", update(chat, "/add@devtrack_bot"), map[string]any{"command": "ask", "reply": addPrompt}},
		{"bare add of another chat", update(2002, "/add"), nil},
		{"reply to the prompt", replyTo(chat, " @ Standup 10:00-10:15 ", true, addPrompt),
			map[string]any{"command": "add", "arg": "@ Standup 10:00-10:15", "date": float64(1796116542)}},
		{"empty reply to the prompt", replyTo(chat, "", true, addPrompt),
			map[string]any{"command": "add", "arg": "", "date": float64(1796116542)}},
		{"reply to the prompt of another chat", replyTo(2002, "Review", true, addPrompt), nil},
		{"reply to the prompt's text from a person", replyTo(chat, "Review", false, addPrompt),
			map[string]any{"command": "help", "reply": help}},
		{"reply to another bot message", replyTo(chat, "Review", true, "Nothing to show."),
			map[string]any{"command": "help", "reply": help}},
		{"command replying to another message", replyTo(chat, "/status", true, "Nothing to show."),
			map[string]any{"command": "status"}},
		{"today", update(chat, "/today"),
			map[string]any{"command": "today", "request": map[string]any{"rerun": true}, "reply": "Running the summary for today."}},
		{"week", update(chat, "/week"), map[string]any{"command": "week"}},
		{"status", update(chat, "/status"), map[string]any{"command": "status"}},
		{"anything else", update(chat, "hello"), map[string]any{"command": "help", "reply": help}},
		{"unknown command", update(chat, "/deploy"), map[string]any{"command": "help", "reply": help}},
		{"other chat", update(2002, "/add Review"), nil},
		{"skip button", press(chat, "skip:2026-03-02"), map[string]any{
			"command": "button", "callbackId": "cb1", "reply": "Skipping the lookup for 2026-03-02.",
			"request": map[string]any{"target": "decision", "day": "2026-03-02", "decision": "skip"},
		}},
		{"keep button", press(chat, "keep:2026-03-02"), map[string]any{
			"command": "button", "callbackId": "cb1", "reply": "Waiting for the VPN on 2026-03-02.",
			"request": map[string]any{"target": "decision", "day": "2026-03-02", "decision": "keep"},
		}},
		{"button of another chat", press(2002, "skip:2026-03-02"), nil},
		{"unknown button", press(chat, "deploy:now"), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			out := route(t, w, c.update)
			if c.want == nil {
				assert.Empty(t, out)
				return
			}
			require.Len(t, out, 1)
			assert.Equal(t, c.want, out[0])
		})
	}
}

func TestTelegramSwitchSendsEachCommandOn(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	assert.Equal(t, []string{"Config"}, w.next("Telegram", 0))
	assert.Equal(t, []string{"Route"}, w.next("Config", 0))
	assert.Equal(t, []string{"Command"}, w.next("Route", 0))
	sw := w.node(t, "Command")
	require.Equal(t, "n8n-nodes-base.switch", sw.Type)
	rules := sw.Parameters["rules"].(map[string]any)["values"].([]any)
	want := map[string]string{
		"add": "Add note", "today": "Sign run", "week": "Read week", "status": "Last commit",
		"button": "Sign button", "help": "Reply", "ask": "Ask note",
	}
	require.Len(t, rules, len(want))
	for i, r := range rules {
		cond := r.(map[string]any)["conditions"].(map[string]any)["conditions"].([]any)[0].(map[string]any)
		assert.Equal(t, "={{ $json.command }}", cond["leftValue"])
		command, _ := cond["rightValue"].(string)
		assert.Equal(t, []string{want[command]}, w.next("Command", i), command)
	}
	trigger := w.node(t, "Telegram")
	assert.Equal(t, []any{"message", "callback_query"}, trigger.Parameters["updates"])
}

// reachable returns the nodes that run after from's main output out, at any depth.
func (w workflow) reachable(from string, out int) []string {
	var seen []string
	queue := w.next(from, out)
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if slices.Contains(seen, n) {
			continue
		}
		seen = append(seen, n)
		for i := range w.Connections[n]["main"] {
			queue = append(queue, w.next(n, i)...)
		}
	}
	return seen
}

func TestTelegramBareAddAsksForTheNote(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	out := route(t, w, update(chat, "/add"))
	require.Len(t, out, 1)
	rules := w.node(t, "Command").Parameters["rules"].(map[string]any)["values"].([]any)
	i := slices.IndexFunc(rules, func(r any) bool {
		cond := r.(map[string]any)["conditions"].(map[string]any)["conditions"].([]any)[0].(map[string]any)
		return cond["rightValue"] == out[0]["command"]
	})
	require.GreaterOrEqual(t, i, 0, "the Switch has a rule for %v", out[0]["command"])
	assert.Equal(t, []string{"Ask note"}, w.reachable("Command", i), "a bare /add writes nothing and runs no Git")

	ask := w.node(t, "Ask note")
	assert.Equal(t, "n8n-nodes-base.telegram", ask.Type)
	assert.Equal(t, "={{ $('Config').first().json.config.chatId }}", ask.Parameters["chatId"])
	assert.Equal(t, addPrompt, evalExpr(t, ask.Parameters["text"].(string), out[0], nil))
	assert.Equal(t, "forceReply", ask.Parameters["replyMarkup"])
	assert.Equal(t, map[string]any{"force_reply": true}, ask.Parameters["forceReply"])
	assert.Contains(t, ask.Credentials, "telegramApi")
}

func TestTelegramReplyToThePromptAddsTheNote(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	dir := t.TempDir()
	out := route(t, w, replyTo(chat, "Retro with QA 16:30-17:00", true, addPrompt))
	require.Len(t, out, 1)
	res := runCode(t, w, "Add note", codeRun{Items: out, Nodes: withConfig(dir)})
	require.Len(t, res.Out, 1)
	assert.True(t, added(t, w, res.Out[0]), "the note goes on to Commit note")
	assert.Len(t, readLines(t, filepath.Join(dir, "events", "2026", "12", "01.remote.jsonl")), 1)

	empty := route(t, w, replyTo(chat, "", true, addPrompt))
	require.Len(t, empty, 1)
	res = runCode(t, w, "Add note", codeRun{Items: empty, Nodes: withConfig(dir)})
	require.Len(t, res.Out, 1)
	assert.Equal(t, "Failed: entry has no text", res.Out[0]["reply"])
	assert.False(t, added(t, w, res.Out[0]), "a refusal takes the reply branch")
}

func TestTelegramButtonPostsTheSignedDecision(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	out := route(t, w, press(chat, "skip:2026-03-02"))
	require.Len(t, out, 1)
	res := runCode(t, w, "Sign button", codeRun{Items: out, Nodes: withConfig("")})
	signed := res.Out[0]
	assert.Equal(t, "https://n8n.example.com/webhook/devtrack/decision", signed["url"])

	decisions := load(t, decisionFile)
	check := runCode(t, decisions, "Check signature", signedPost(signed["body"].(string), signed["signature"].(string)))
	require.Equal(t, float64(200), check.Out[0]["status"])
	recorded := runCode(t, decisions, "Record answer", codeRun{Items: check.Out})
	assert.Equal(t, map[string]any{"2026-03-02": "skip"}, recorded.StaticData["decisions"])

	assert.Equal(t, []string{"Post button"}, w.next("Sign button", 0))
	assertSignedPost(t, w.node(t, "Post button"))
	assert.Equal(t, []string{"Answer button"}, w.next("Post button", 0))
	assert.Equal(t, "answerQuery", w.node(t, "Answer button").Parameters["operation"])
}

func TestTelegramTodayRunsTheDailySummary(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	out := route(t, w, update(chat, "/today"))
	res := runCode(t, w, "Sign run", codeRun{Items: out, Nodes: withConfig("")})
	body, _ := res.Out[0]["body"].(string)
	assert.Contains(t, body, `"rerun":true`)
	assert.Equal(t, "https://n8n.example.com/webhook/devtrack/daily", res.Out[0]["url"])
	check := runCode(t, load(t, dailyFile), "Check signature", signedPost(body, res.Out[0]["signature"].(string)))
	assert.Equal(t, float64(200), check.Out[0]["status"])
	assert.Equal(t, []string{"Post run"}, w.next("Sign run", 0))
	assertSignedPost(t, w.node(t, "Post run"))
}

func TestTelegramWeekSendsTheCurrentReport(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	c := reportCase{day: "2026-12-01"}
	name, err := report.RenderFilename(report.WeeklyDaysFilename, time.Date(2026, 12, 2, 1, 30, 0, 0, jakarta))
	require.NoError(t, err)
	dir := logRepo(t, c, settings(t, "weekly-days"), "")
	long := "# Week\n\n" + strings.Repeat("- a line of the report\n", 400)
	writeFile(t, dir, name, []byte(long))

	res := runCode(t, w, "Read week", codeRun{
		Items: []map[string]any{{"command": "week"}},
		Nodes: withConfig(dir),
		Now:   "2026-12-01T18:30:00Z",
	})
	require.Greater(t, len(res.Out), 1, "long reports go in several messages")
	var got strings.Builder
	for _, o := range res.Out {
		reply, _ := o["reply"].(string)
		assert.LessOrEqual(t, len(reply), 4096)
		got.WriteString(reply)
	}
	assert.Equal(t, long, got.String())

	empty := runCode(t, w, "Read week", codeRun{
		Items: []map[string]any{{"command": "week"}},
		Nodes: withConfig(t.TempDir()),
	})
	assert.Equal(t, []map[string]any{{"reply": "Nothing to show."}}, empty.Out)
}

func TestTelegramStatusCountsTodaysEvents(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	dir := t.TempDir()
	day := "events/2026/12/02"
	writeFile(t, dir, day+".jsonl", []byte(`{"v":1,"id":"a"}`+"\n"+`{"v":1,"id":"b"}`+"\n"))
	writeFile(t, dir, day+".remote.jsonl", []byte(`{"v":1,"id":"b"}`+"\n"+`{"v":1,"id":"c"}`+"\n"))
	res := runCode(t, w, "Status", codeRun{
		Items: []map[string]any{{"exitCode": 0, "stdout": "2026-12-01T20:00:00+07:00 docs: 2026-12-01"}},
		Nodes: withConfig(dir),
		Now:   "2026-12-01T18:30:00Z", // 2 December in the configured zone
	})
	assert.Equal(t, []map[string]any{{
		"reply": "Last log repo commit: 2026-12-01T20:00:00+07:00 docs: 2026-12-01\nEvents today: 3",
	}}, res.Out)
	assert.Equal(t, []string{"Status"}, w.next("Last commit", 0))
}
