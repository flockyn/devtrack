package n8n_test

import (
	"fmt"
	"path/filepath"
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

func TestTelegramBareAddAsksForTheNote(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	assert.Empty(t, w.Connections["Ask note"], "a bare /add writes nothing and runs no Git")
	ask := w.node(t, "Ask note")
	assert.Equal(t, "n8n-nodes-base.telegram", ask.Type)
	assert.Equal(t, "={{ $('Config').first().json.config.chatId }}", ask.Parameters["chatId"])
	text := evalExpr(t, ask.Parameters["text"].(string), map[string]any{"reply": addPrompt}, nil)
	assert.Equal(t, addPrompt, telegramText(t, ask, text.(string)), "the prompt Route recognises")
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

// weekDir returns a log repo whose week of Monday 2026-12-07 holds the
// report file text, or no report file when text is empty.
func weekDir(t *testing.T, text string) string {
	t.Helper()
	dir := logRepo(t, reportCase{day: "2026-12-07"}, settings(t, "weekly-days"), "")
	if text != "" {
		name, err := report.RenderFilename(report.WeeklyDaysFilename, time.Date(2026, 12, 7, 13, 45, 0, 0, jakarta))
		require.NoError(t, err)
		writeFile(t, dir, name, []byte(text))
	}
	return dir
}

// ifTrue reports whether the If node called name takes its true branch for item.
func ifTrue(t *testing.T, w workflow, name string, item map[string]any, nodes map[string][]map[string]any) bool {
	t.Helper()
	cond := w.node(t, name).Parameters["conditions"].(map[string]any)["conditions"].([]any)[0].(map[string]any)
	return evalExpr(t, cond["leftValue"].(string), item, nodes) == true
}

// weekCard runs /week on the log repo dir at 13:45 on Monday 2026-12-07,
// with the Drive search's output drive, and returns the messages Send card
// sends.
func weekCard(t *testing.T, dir string, drive map[string]any) []string {
	t.Helper()
	w := load(t, telegramFile)
	nodes := withConfig(dir)
	read := runCode(t, w, "Read week", codeRun{
		Items: []map[string]any{{"command": "week"}},
		Nodes: nodes,
		Now:   "2026-12-07T06:45:00Z",
	})
	require.Len(t, read.Out, 1)
	nodes["Read week"] = read.Out
	in := read.Out
	if ifTrue(t, w, "Week file?", read.Out[0], nodes) {
		in = []map[string]any{drive}
	}
	res := runCode(t, w, "Week card", codeRun{Items: in, Nodes: nodes})
	return sentCards(t, w, res.Out, nodes)
}

// sentCards returns the texts Send card sends for items, checking that
// Telegram takes each.
func sentCards(t *testing.T, w workflow, items []map[string]any, nodes map[string][]map[string]any) []string {
	t.Helper()
	send := w.node(t, "Send card")
	var texts []string
	for _, item := range items {
		text, _ := evalExpr(t, send.Parameters["text"].(string), item, nodes).(string)
		telegramHTML(t, send, text)
		texts = append(texts, text)
	}
	return texts
}

const weekHeader = "\U0001F5D3️ <b>Week 50 · Dec 07 – Dec 11</b>"

func TestTelegramWeekSendsTheWeekAsACard(t *testing.T) {
	t.Parallel()
	text := "# Weekly Activity Log - W50 (Dec_07 - Dec_11)\n\n" + cardSection +
		"\n## Tuesday - Dec_08\n\n## Wednesday - Dec_09\n\n- Meeting\n    - sprint\n\n## Thursday - Dec_10\n"
	link := "https://drive.example/f1?a=1&b=<2>"
	texts := weekCard(t, weekDir(t, text), map[string]any{"id": "f1", "webViewLink": link})
	assert.Equal(t, []string{weekHeader + "\n3 entries over 2 days\n\n" +
		"<b>Monday, Dec 07</b>\n" + cardBullets +
		"\n<b>Wednesday, Dec 09</b>\n• Meeting\n    • sprint\n" +
		"\n\U0001F4C4 2026_W50_Dec_07-Dec_11 · \U0001F517 <a href=\"https://drive.example/f1?a=1&amp;b=&lt;2&gt;\">Drive</a>"}, texts)

	texts = weekCard(t, weekDir(t, "## Monday - Dec_07\n\n- Meeting\n"), map[string]any{})
	assert.Equal(t, []string{weekHeader + "\n1 entry over 1 day\n\n<b>Monday, Dec 07</b>\n• Meeting\n" +
		"\n\U0001F4C4 2026_W50_Dec_07-Dec_11"}, texts, "no link without the .docx in Drive")
}

func TestTelegramWeekSaysWhenThereIsNoReport(t *testing.T) {
	t.Parallel()
	empty := "# Weekly Activity Log - W50 (Dec_07 - Dec_11)\n\n## Monday - Dec_07\n\n## Tuesday - Dec_08\n"
	for name, text := range map[string]string{"no file": "", "empty days": empty, "blank file": "\n"} {
		texts := weekCard(t, weekDir(t, text), map[string]any{"id": "f1"})
		assert.Equal(t, []string{weekHeader + "\nNo report yet this week."}, texts, name)
	}
}

func TestTelegramWeekSplitsALongWeekBetweenDays(t *testing.T) {
	t.Parallel()
	days := []struct{ heading, label string }{
		{"Monday - Dec_07", "Monday, Dec 07"}, {"Tuesday - Dec_08", "Tuesday, Dec 08"},
		{"Wednesday - Dec_09", "Wednesday, Dec 09"}, {"Thursday - Dec_10", "Thursday, Dec 10"},
		{"Friday - Dec_11", "Friday, Dec 11"},
	}
	var text, bullets strings.Builder
	var blocks []string // the card's block of each day
	for d, day := range days {
		n := 12
		if d == len(days)-1 {
			n = 45 // too long for one message alone
		}
		text.WriteString("## " + day.heading + "\n\n")
		block := "<b>" + day.label + "</b>"
		for i := range n {
			line := fmt.Sprintf("Entry %d.%02d: fixed a_b & <c> in [#%d](https://git.example.com/mr/%d) ", d, i, i, i)
			text.WriteString("- " + line + strings.Repeat("x", 100-len(line)) + "\n")
			bullet := fmt.Sprintf("• Entry %d.%02d: fixed a_b &amp; &lt;c&gt; in <a href=\"https://git.example.com/mr/%d\">#%d</a> ", d, i, i, i) +
				strings.Repeat("x", 100-len(line))
			block += "\n" + bullet
			bullets.WriteString(bullet + "\n")
		}
		text.WriteString("\n")
		blocks = append(blocks, block)
	}
	require.Greater(t, text.Len(), 6000)

	texts := weekCard(t, weekDir(t, text.String()), map[string]any{"id": "f1"})

	require.GreaterOrEqual(t, len(texts), 3)
	assert.True(t, strings.HasPrefix(texts[0], weekHeader+"\n93 entries over 5 days\n\n<b>Monday, Dec 07</b>\n"), texts[0])
	assert.True(t, strings.HasSuffix(texts[len(texts)-1], "\n\n\U0001F4C4 2026_W50_Dec_07-Dec_11"))
	for _, block := range blocks[:len(blocks)-1] {
		n := 0
		for _, text := range texts {
			if strings.Contains(text, block) {
				n++
			}
		}
		assert.Equal(t, 1, n, "a day that fits is not split: %.30s", block)
	}
	var got strings.Builder
	for _, line := range strings.Split(strings.Join(texts, "\n"), "\n") {
		if strings.HasPrefix(line, "• ") {
			got.WriteString(line + "\n")
		}
	}
	assert.Equal(t, bullets.String(), got.String(), "every bullet once, in order, whole")
	for _, text := range texts {
		assert.Equal(t, text, strings.Trim(text, "\n"), "no part starts or ends with a blank line")
	}
}

func TestTelegramWeekLooksUpTheDocxInDrive(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	assert.Equal(t, []string{"Week file?"}, w.next("Read week", 0))
	assert.Equal(t, []string{"Find week in Drive"}, w.next("Week file?", 0))
	assert.Equal(t, []string{"Week card"}, w.next("Week file?", 1))
	assert.Equal(t, []string{"Week card"}, w.next("Find week in Drive", 0))
	assert.Equal(t, []string{"Send card"}, w.next("Week card", 0))
	assert.Equal(t, "={{ $json.text }}", w.node(t, "Send card").Parameters["text"])

	find := w.node(t, "Find week in Drive")
	assert.Equal(t, "n8n-nodes-base.googleDrive", find.Type)
	assert.Contains(t, find.Credentials, "googleDriveOAuth2Api")
	assert.Equal(t, "={{ $('Read week').first().json.name }}.docx", find.Parameters["queryString"])
	filter, _ := find.Parameters["filter"].(map[string]any)
	folder, _ := filter["folderId"].(map[string]any)
	assert.Equal(t, "={{ $('Config').first().json.config.driveFolderId }}", folder["value"])
	// Drive answers with only id and name unless asked for more; the card links webViewLink.
	assert.Equal(t, map[string]any{"fields": []any{"id", "name", "webViewLink"}}, find.Parameters["options"])
	assert.Equal(t, "continueRegularOutput", find.OnError, "a Drive failure still sends the card")
	assert.True(t, find.AlwaysOutputData, "a week without its .docx still sends the card")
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
