package n8n_test

import (
	"regexp"
	"strings"
	"testing"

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

func TestSendReportReadsBackAsWritten(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	send := w.node(t, "Send report")
	section := "## Monday - Dec_07\n\n- Fixed *bold* and `code` in [x](y)\n- Escaped <b> & &amp; in snake_case"
	link := "https://drive.example/f1?a=1&b=<2>"
	for _, c := range []struct {
		name   string
		answer map[string]any
		drive  map[string]any
		want   string
	}{
		{"uploaded", map[string]any{"section": section, "fallback": false},
			map[string]any{"id": "f1", "webViewLink": link}, section + "\nDrive: " + link},
		{"plain list after a failed upload", map[string]any{"section": section, "fallback": true, "problems": []any{"no <b>", "a_b & *c*"}},
			map[string]any{}, section + "\n(Plain list: the LLM answer was not used: no <b>; a_b & *c*)\nThe Drive upload failed."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			text := evalExpr(t, send.Parameters["text"].(string), c.drive, map[string][]map[string]any{"Check answer": {c.answer}})
			assert.Equal(t, c.want, telegramText(t, send, text.(string)))
		})
	}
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
			text, _ := n.Parameters["text"].(string)
			assert.True(t, strings.HasPrefix(text, "={{ (") && strings.HasSuffix(text, ")"+escapeHTML+" }}"),
				"%s: %s escapes its whole text: %s", file, n.Name, text)
			assert.Equal(t, 1, strings.Count(text, "{{"), "%s: %s is one expression", file, n.Name)
		}
	}
	assert.Equal(t, map[string][]string{
		dailyFile:    {"Send report", "No activity", "Report failure"},
		decisionFile: {"Ask about the VPN"},
		telegramFile: {"Reply added", "Reply running", "Reply", "Ask note"},
	}, found)
}
