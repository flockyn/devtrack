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
	w := load(t, dailyFile)
	answer["path"] = "logs/2026/2026_W50_Dec_07-Dec_11.md"
	nodes := map[string][]map[string]any{
		"Once a day":   {{"day": "2026-12-07", "fallback": false, "rerun": false}},
		"Check answer": {answer},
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

func TestReportCardSendsTheSectionAsACard(t *testing.T) {
	t.Parallel()
	link := "https://drive.example/f1?a=1&b=<2>"
	texts := reportCard(t, map[string]any{"section": cardSection, "fallback": false},
		map[string]any{"id": "f1", "webViewLink": link})
	assert.Equal(t, []string{"📝 <b>Monday, Dec 07</b> · W50\n2 entries\n\n" + cardBullets +
		"\n📄 2026_W50_Dec_07-Dec_11 · 🔗 <a href=\"https://drive.example/f1?a=1&amp;b=&lt;2&gt;\">Drive</a>"}, texts)
}

func TestReportCardTellsAPlainListAndAFailedUpload(t *testing.T) {
	t.Parallel()
	texts := reportCard(t, map[string]any{"section": cardSection, "fallback": true, "problems": []any{"no <b>", "a_b & *c*"}},
		map[string]any{"error": map[string]any{"message": "quota"}})
	assert.Equal(t, []string{"📝 <b>Monday, Dec 07</b> · W50\n2 entries\n\n" + cardBullets +
		"\n⚠️ Plain list: the LLM answer was not used (no &lt;b&gt;; a_b &amp; *c*)\n" +
		"\n📄 2026_W50_Dec_07-Dec_11 · ⚠️ Drive upload failed"}, texts)
}

func TestReportCardCountsOneEntry(t *testing.T) {
	t.Parallel()
	texts := reportCard(t, map[string]any{"section": "## Monday - Dec_07\n\n- Meeting\n    - sprint\n", "fallback": false},
		map[string]any{"id": "f1"})
	require.Len(t, texts, 1)
	assert.Contains(t, texts[0], "\n1 entry\n\n• Meeting\n    • sprint\n")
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
	assert.True(t, strings.HasPrefix(texts[0], "\U0001F4DD <b>Monday, Dec 07</b> \u00b7 W50\n60 entries\n\n\u2022 Entry 00"), texts[0])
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
	nodes := map[string][]map[string]any{"Once a day": {{"day": "2026-12-07", "fallback": false, "rerun": false}}}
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
		telegramFile: {"Reply added", "Reply running", "Reply", "Ask note", "Send card"},
	}, found)
}
