package n8n_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// htmlEntity matches the entities Telegram's HTML parse mode accepts.
var htmlEntity = regexp.MustCompile(`^&(lt|gt|amp|quot|#[0-9]+|#x[0-9a-fA-F]+);`)

// telegramText returns the text Telegram shows for s sent by the sendMessage
// node n. It fails the test when n does not send HTML or when Telegram would
// read a tag or refuse an entity in s.
func telegramText(t *testing.T, n node, s string) string {
	t.Helper()
	fields, _ := n.Parameters["additionalFields"].(map[string]any)
	require.Equal(t, "HTML", fields["parse_mode"], "%s: n8n sends legacy Markdown without a parse mode", n.Name)
	var b strings.Builder
	for i := 0; i < len(s); {
		switch s[i] {
		case '<', '>':
			require.Failf(t, "unescaped markup", "%s: %q at byte %d of %q", n.Name, s[i], i, s)
		case '&':
			m := htmlEntity.FindString(s[i:])
			require.NotEmpty(t, m, "%s: bare & at byte %d of %q", n.Name, i, s)
			b.WriteString(map[string]string{"&lt;": "<", "&gt;": ">", "&amp;": "&", "&quot;": `"`}[m])
			i += len(m)
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// htmlTag matches the tags the cards use: <b>, <code> and <a href="...">.
var htmlTag = regexp.MustCompile(`^<(/?)(b|code|a)( href="[^"<>]*")?>`)

// telegramHTML fails the test when Telegram's HTML parse mode would refuse s,
// sent by the sendMessage node n: an unknown or unclosed tag, a bare & or >,
// or more than 4096 characters.
func telegramHTML(t *testing.T, n node, s string) {
	t.Helper()
	fields, _ := n.Parameters["additionalFields"].(map[string]any)
	require.Equal(t, "HTML", fields["parse_mode"], "%s: n8n sends legacy Markdown without a parse mode", n.Name)
	require.LessOrEqual(t, len(utf16.Encode([]rune(s))), 4096, "%s: too long for one message", n.Name)
	var open []string
	for i := 0; i < len(s); {
		switch s[i] {
		case '<':
			m := htmlTag.FindStringSubmatch(s[i:])
			require.NotNil(t, m, "%s: unknown tag at byte %d of %q", n.Name, i, s)
			if m[1] == "/" {
				require.NotEmpty(t, open, "%s: %s closes nothing in %q", n.Name, m[0], s)
				require.Equal(t, m[2], open[len(open)-1], "%s: %s in %q", n.Name, m[0], s)
				open = open[:len(open)-1]
			} else {
				require.Equal(t, m[2] == "a", m[3] != "", "%s: %s in %q", n.Name, m[0], s)
				open = append(open, m[2])
			}
			i += len(m[0])
			continue
		case '>':
			require.Failf(t, "unescaped markup", "%s: > at byte %d of %q", n.Name, i, s)
		case '&':
			require.NotEmpty(t, htmlEntity.FindString(s[i:]), "%s: bare & at byte %d of %q", n.Name, i, s)
		}
		i++
	}
	require.Empty(t, open, "%s: unclosed tags in %q", n.Name, s)
}

// reportCard runs Report card for the day 2026-12-07 with Check answer's
// output answer and the Drive node's output drive, and returns the messages
// Send report sends.
func reportCard(t *testing.T, answer, drive map[string]any) []string {
	t.Helper()
	return reportCardAfter(t, []map[string]any{{"exitCode": 0, "stdout": "", "stderr": ""}}, answer, drive)
}

// reportCardAfter runs Report card as reportCard does, after Take lock's
// output lock.
func reportCardAfter(t *testing.T, lock []map[string]any, answer, drive map[string]any) []string {
	t.Helper()
	w := load(t, dailyFile)
	answer["path"] = "logs/2026/2026_W50_Dec_07-Dec_11.md"
	nodes := map[string][]map[string]any{
		"Once a day":   {{"day": "2026-12-07", "fallback": false, "rerun": false}},
		"Check answer": {answer},
		"Take lock":    lock,
	}
	res := runCode(t, w, "Report card", codeRun{Items: []map[string]any{drive}, Nodes: nodes})
	return sentCards(t, w, "Send report", res.Out, nodes)
}

// sentCards returns the texts the sendMessage node called name sends for
// items, checking that Telegram takes each.
func sentCards(t *testing.T, w workflow, name string, items []map[string]any, nodes map[string][]map[string]any) []string {
	t.Helper()
	send := w.node(t, name)
	var texts []string
	for _, item := range items {
		text, _ := evalExpr(t, send.Parameters["text"].(string), item, nodes).(string)
		telegramHTML(t, send, text)
		texts = append(texts, text)
	}
	return texts
}

const cardSection = "## Monday - Dec_07\n\n- Fixed *bold* and `code` in [x](https://e.example/a?b=1&c=\"2\")\n" +
	"    - Escaped <b> & &amp; in snake_case Dec_07\n- **Bold** item\n"

const cardBullets = "• Fixed *bold* and <code>code</code> in <a href=\"https://e.example/a?b=1&amp;c=&quot;2&quot;\">x</a>\n" +
	"    • Escaped &lt;b&gt; &amp; &amp;amp; in snake_case Dec_07\n• <b>Bold</b> item\n"

// standupSection is a day in the stand-up layout, and standupCard its card
// without the footer.
const (
	standupSection = "## Monday - Dec_07\n\n**✅ Done**\n\n" +
		"- **Referral rewards for partners** · API Gateway · merged · [#474](https://git.example.com/acme/api/-/merge_requests/474) · 09:12–11:40\n" +
		"    - Added rewards for partners whose referral link brought in a sign-up.\n" +
		"- **Release drafts for three services** · waiting for review · [#27](https://git.example.com/acme/sms/-/merge_requests/27), " +
		"[#79](https://git.example.com/acme/news/-/merge_requests/79), [#17](https://git.example.com/acme/bundle/-/merge_requests/17) · 15:20–16:45\n" +
		"- **Sprint planning** · meeting · 10:00–11:00\n\n" +
		"**➡️ Next**\n\n- Follow up on the release reviews.\n"
	standupCard = "🗓️ <b>Monday, Dec 07</b> · 3 done\n\n✅ <b>Done</b>\n\n" +
		"1. <b>Referral rewards for partners</b>\n" +
		"📦 API Gateway · 🟢 merged · 🔗 <a href=\"https://git.example.com/acme/api/-/merge_requests/474\">#474</a> · 🕙 09:12–11:40\n" +
		"💬 Added rewards for partners whose referral link brought in a sign-up.\n\n" +
		"2. <b>Release drafts for three services</b>\n" +
		"🟡 waiting for review · 🔗 <a href=\"https://git.example.com/acme/sms/-/merge_requests/27\">#27</a> · " +
		"🔗 <a href=\"https://git.example.com/acme/news/-/merge_requests/79\">#79</a> · " +
		"🔗 <a href=\"https://git.example.com/acme/bundle/-/merge_requests/17\">#17</a> · 🕙 15:20–16:45\n\n" +
		"3. <b>Sprint planning</b>\n👥 meeting · 🕙 10:00–11:00\n\n" +
		"➡️ <b>Next</b>\n• Follow up on the release reviews.\n"
)

func TestReportCardSendsTheSectionAsACard(t *testing.T) {
	t.Parallel()
	link := "https://drive.example/f1?a=1&b=<2>"
	texts := reportCard(t, map[string]any{"section": standupSection, "fallback": false},
		map[string]any{"id": "f1", "webViewLink": link})
	assert.Equal(t, []string{standupCard +
		"\n📄 2026_W50_Dec_07-Dec_11 · 🔗 <a href=\"https://drive.example/f1?a=1&amp;b=&lt;2&gt;\">Drive</a>"}, texts)
}

func TestReportCardShowsTheBlockers(t *testing.T) {
	t.Parallel()
	section := "## Monday - Dec_07\n\n**✅ Done**\n\n- **Checkout retry** · Shop · in progress, checks failing · 10:02–16:10\n\n" +
		"**🚧 Blockers**\n\n- Waiting for the payment sandbox key.\n    - Asked the bank twice.\n"
	texts := reportCard(t, map[string]any{"section": section, "fallback": false}, map[string]any{"id": "f1"})
	assert.Equal(t, []string{"🗓️ <b>Monday, Dec 07</b> · 1 done\n\n✅ <b>Done</b>\n\n" +
		"1. <b>Checkout retry</b>\n📦 Shop · 🔴 in progress, checks failing · 🕙 10:02–16:10\n\n" +
		"🚧 <b>Blockers</b>\n• Waiting for the payment sandbox key.\n    • Asked the bank twice.\n" +
		"\n📄 2026_W50_Dec_07-Dec_11 · 🔗 Drive"}, texts)
}

func TestReportCardTellsAProjectNamedLikeAStatusFromTheStatus(t *testing.T) {
	t.Parallel()
	section := "## Monday - Dec_07\n\n**✅ Done**\n\n- **Beta sign-up** · closed-beta · merged · 10:00\n" +
		"- **Rate limits** · merged-api · in progress, checks passing · 11:00\n"
	texts := reportCard(t, map[string]any{"section": section, "fallback": false}, map[string]any{"id": "f1"})
	assert.Equal(t, []string{"🗓️ <b>Monday, Dec 07</b> · 2 done\n\n✅ <b>Done</b>\n\n" +
		"1. <b>Beta sign-up</b>\n📦 closed-beta · 🟢 merged · 🕙 10:00\n\n" +
		"2. <b>Rate limits</b>\n📦 merged-api · 🟡 in progress, checks passing · 🕙 11:00\n" +
		"\n📄 2026_W50_Dec_07-Dec_11 · 🔗 Drive"}, texts)
}

func TestReportCardShowsAReviewAndAnApproval(t *testing.T) {
	t.Parallel()
	section := "## Monday - Dec_07\n\n**✅ Done**\n\n" +
		"- **Partner sign-up** · Shop · reviewed · [#8](https://git.example.com/acme/shop/-/merge_requests/8)\n" +
		"- **Rate limit** · API Gateway · approved · [#9](https://git.example.com/acme/api/-/merge_requests/9)\n" +
		"- **Reviews** · Web · reviewed, approved · [#3](https://git.example.com/acme/web/-/merge_requests/3)\n"
	texts := reportCard(t, map[string]any{"section": section, "fallback": false}, map[string]any{"id": "f1"})
	assert.Equal(t, []string{"🗓️ <b>Monday, Dec 07</b> · 3 done\n\n✅ <b>Done</b>\n\n" +
		"1. <b>Partner sign-up</b>\n📦 Shop · 👀 reviewed · 🔗 <a href=\"https://git.example.com/acme/shop/-/merge_requests/8\">#8</a>\n\n" +
		"2. <b>Rate limit</b>\n📦 API Gateway · 👍 approved · 🔗 <a href=\"https://git.example.com/acme/api/-/merge_requests/9\">#9</a>\n\n" +
		"3. <b>Reviews</b>\n📦 Web · 👍 reviewed, approved · 🔗 <a href=\"https://git.example.com/acme/web/-/merge_requests/3\">#3</a>\n" +
		"\n📄 2026_W50_Dec_07-Dec_11 · 🔗 Drive"}, texts)
}

func TestReportCardRendersASectionOfTheEarlierLayout(t *testing.T) {
	t.Parallel()
	texts := reportCard(t, map[string]any{"section": cardSection, "fallback": false}, map[string]any{"id": "f1"})
	assert.Equal(t, []string{"🗓️ <b>Monday, Dec 07</b> · 2 done\n\n" + cardBullets + "\n📄 2026_W50_Dec_07-Dec_11 · 🔗 Drive"}, texts)
}

func TestReportCardTellsAPlainListAndAFailedUpload(t *testing.T) {
	t.Parallel()
	texts := reportCard(t, map[string]any{"section": cardSection, "fallback": true, "problems": []any{"no <b>", "a_b & *c*"}},
		map[string]any{"error": map[string]any{"message": "quota"}})
	assert.Equal(t, []string{"🗓️ <b>Monday, Dec 07</b> · 2 done\n" +
		"⚠️ Plain list: the LLM answer was not used (no &lt;b&gt;; a_b &amp; *c*)\n\n" + cardBullets +
		"\n📄 2026_W50_Dec_07-Dec_11 · ⚠️ Drive copy failed: quota"}, texts)
}

func TestReportCardTellsWhyTheDriveCopyFailed(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	_, nodes := driveDir(t, publishedToml(t, "word"))
	thrown := tryCode(t, w, "Drive file", codeRun{Items: []map[string]any{{}}, Nodes: nodes}).Error
	unknown, _, _ := strings.Cut(strings.TrimPrefix(thrown, "Error: "), "\n")
	tests := map[string]struct {
		drive map[string]any
		want  string
	}{
		// A Code node's error output carries the message as a string.
		"unknown format": {map[string]any{"error": unknown},
			"⚠️ Drive copy failed: the Drive format &quot;word&quot; is not one this workflow knows; update the n8n workflows"},
		"Drive error": {map[string]any{"error": map[string]any{"message": "File not found: <id>"}},
			"⚠️ Drive copy failed: File not found: &lt;id&gt;"},
		"no file, no error": {map[string]any{}, "⚠️ Drive upload failed"},
		"first failed step": {map[string]any{"error": map[string]any{"message": `The credential "Drive" needs to be reconnected.`}, "step": "Upload as Google Doc"},
			"⚠️ Drive copy failed at Upload as Google Doc: The credential &quot;Drive&quot; needs to be reconnected."},
		"failed Code step": {map[string]any{"error": unknown, "step": "Drive file"},
			"⚠️ Drive copy failed at Drive file: the Drive format &quot;word&quot; is not one this workflow knows; update the n8n workflows"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			texts := reportCard(t, map[string]any{"section": cardSection, "fallback": false}, tt.drive)
			require.Len(t, texts, 1)
			assert.True(t, strings.HasSuffix(texts[0], "\n📄 2026_W50_Dec_07-Dec_11 · "+tt.want), texts[0])
		})
	}
}

func TestReportCardTellsATemporaryDocLeftBehind(t *testing.T) {
	t.Parallel()
	texts := reportCard(t, map[string]any{"section": cardSection, "fallback": false},
		map[string]any{"id": "f1", "tempDoc": "2026_W50_Dec_07-Dec_11.docx (converting)"})
	assert.Equal(t, []string{"🗓️ <b>Monday, Dec 07</b> · 2 done\n\n" + cardBullets + "\n📄 2026_W50_Dec_07-Dec_11 · 🔗 Drive\n" +
		"⚠️ The temporary Google Doc 2026_W50_Dec_07-Dec_11.docx (converting) was left in the Drive folder"}, texts)
}

func TestReportCardCountsOneEntry(t *testing.T) {
	t.Parallel()
	texts := reportCard(t, map[string]any{"section": "## Monday - Dec_07\n\n- Meeting\n    - sprint\n", "fallback": false},
		map[string]any{"id": "f1"})
	require.Len(t, texts, 1)
	assert.Contains(t, texts[0], " · 1 done\n\n• Meeting\n    • sprint\n")
	assert.True(t, strings.HasSuffix(texts[0], " \u00b7 \U0001F517 Drive"), "no link without webViewLink: %s", texts[0])
}

func TestReportCardSplitsALongReportBetweenBullets(t *testing.T) {
	t.Parallel()
	var section, want strings.Builder
	section.WriteString("## Monday - Dec_07\n\n")
	for i := range 60 {
		line := fmt.Sprintf("Entry %02d: fixed a_b & <c> in [#%d](https://git.example.com/mr/%d) ", i, i, i)
		section.WriteString("- " + line + strings.Repeat("x", 100-len(line)) + "\n")
		want.WriteString(fmt.Sprintf("\u2022 Entry %02d: fixed a_b &amp; &lt;c&gt; in <a href=\"https://git.example.com/mr/%d\">#%d</a> ", i, i, i) +
			strings.Repeat("x", 100-len(line)) + "\n")
	}
	require.Greater(t, section.Len(), 6000)

	texts := reportCard(t, map[string]any{"section": section.String(), "fallback": false}, map[string]any{"id": "f1"})

	require.GreaterOrEqual(t, len(texts), 2)
	all := strings.Join(texts, "\n")
	assert.True(t, strings.HasPrefix(texts[0], "\U0001F5D3\ufe0f <b>Monday, Dec 07</b> \u00b7 60 done\n\n\u2022 Entry 00"), texts[0])
	assert.True(t, strings.HasSuffix(texts[len(texts)-1], "\n\n\U0001F4C4 2026_W50_Dec_07-Dec_11 \u00b7 \U0001F517 Drive"))
	var got strings.Builder
	for _, line := range strings.Split(all, "\n") {
		if strings.HasPrefix(line, "\u2022 ") {
			got.WriteString(line + "\n")
		}
	}
	assert.Equal(t, want.String(), got.String(), "every bullet once, in order, whole")
	for _, text := range texts {
		assert.Equal(t, text, strings.Trim(text, "\n"), "no part starts or ends with a blank line")
	}
}

func TestDailyStatusMessages(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	nodes := map[string][]map[string]any{
		"Once a day": {{"day": "2026-12-07", "fallback": false, "rerun": false}},
		"Take lock":  {{"exitCode": 0, "stdout": "", "stderr": ""}},
	}
	for _, c := range []struct {
		node string
		item map[string]any
		want string
	}{
		{"No activity", map[string]any{"empty": true}, "\U0001F4ED <b>No activity</b> \u00b7 Monday, Dec 07\nNo Git activity today."},
		{"Report failure", map[string]any{"error": map[string]any{"message": "no <b> & a_b"}},
			"\u274c <b>Summary failed</b> \u00b7 Monday, Dec 07\nno &lt;b&gt; &amp; a_b"},
		{"Report failure", map[string]any{"error": "git: exit 1"}, "\u274c <b>Summary failed</b> \u00b7 Monday, Dec 07\ngit: exit 1"},
	} {
		n := w.node(t, c.node)
		text, _ := evalExpr(t, n.Parameters["text"].(string), c.item, nodes).(string)
		telegramHTML(t, n, text)
		assert.Equal(t, c.want, text, c.node)
	}
}

// cards are the messages that send HTML of their own, by workflow file.
var cards = map[string]map[string]bool{
	dailyFile:    {"Send report": true, "No activity": true, "Report failure": true},
	telegramFile: {"Send card": true},
}

// escapeHTML ends each sendMessage text: it escapes the whole message, so
// Telegram's HTML parse mode reads none of it as markup.
const escapeHTML = ".replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')"

// sendsMessage reports whether the Telegram node n sends a message.
func sendsMessage(n node) bool {
	resource, _ := n.Parameters["resource"].(string)
	operation, _ := n.Parameters["operation"].(string)
	return n.Type == "n8n-nodes-base.telegram" && (resource == "" || resource == "message") &&
		(operation == "" || operation == "sendMessage")
}

func TestTelegramMessagesAreEscapedHTML(t *testing.T) {
	t.Parallel()
	found := map[string][]string{}
	for _, file := range workflowFiles {
		for _, n := range load(t, file).Nodes {
			if !sendsMessage(n) {
				continue
			}
			found[file] = append(found[file], n.Name)
			fields, _ := n.Parameters["additionalFields"].(map[string]any)
			assert.Equal(t, "HTML", fields["parse_mode"], "%s: %s", file, n.Name)
			assert.Equal(t, false, fields["appendAttribution"], "%s: %s", file, n.Name)
			if cards[file][n.Name] {
				continue // sends HTML, which TestReportCard*, TestDailyStatusMessages and TestTelegramWeek* check
			}
			text, _ := n.Parameters["text"].(string)
			assert.True(t, strings.HasPrefix(text, "={{ (") && strings.HasSuffix(text, ")"+escapeHTML+" }}"),
				"%s: %s escapes its whole text: %s", file, n.Name, text)
			assert.Equal(t, 1, strings.Count(text, "{{"), "%s: %s is one expression", file, n.Name)
		}
	}
	assert.Equal(t, map[string][]string{
		dailyFile:    {"Send report", "No activity", "Report failure"},
		decisionFile: {"Ask about the VPN"},
		telegramFile: {"Reply failed", "Reply added", "Reply running", "Reply", "Ask note", "Send card"},
	}, found)
}
