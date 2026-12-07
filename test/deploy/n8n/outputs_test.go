package n8n_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDailyCommitsTheReport(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	assert.Equal(t, []string{"Ask again"}, w.next("Rejected?", 0))
	assert.Equal(t, []string{"Commit report"}, w.next("Rejected?", 1))
	cmd, _ := w.node(t, "Commit report").Parameters["command"].(string)
	assert.Contains(t, cmd, `git add -- "{{ $json.path }}" "{{ $json.generated }}"`)
	assert.Contains(t, cmd, `git commit -q -m "docs: {{ $json.day }}"`, "the message local mode commits with")
	assert.Contains(t, cmd, "git push")
}

func TestDailyUploadsTheDocxToDrive(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	assert.Equal(t, []string{"Convert to .docx"}, w.next("Commit report", 0))
	cmd, _ := w.node(t, "Convert to .docx").Parameters["command"].(string)
	assert.Regexp(t, `\{\{ \$\('Config'\)\.first\(\)\.json\.config\.devtrack \}\}" convert docx "[^"]+/\{\{ \$\('Check answer'\)\.first\(\)\.json\.path \}\}" -o "`, cmd)

	drive := w.ofType("n8n-nodes-base.googleDrive")
	require.Len(t, drive, 3, "find, update and upload")
	for _, n := range drive {
		assert.Contains(t, n.Credentials, "googleDriveOAuth2Api", n.Name)
	}
	assert.Equal(t, []string{"Find in Drive"}, w.next("Convert to .docx", 0))
	assert.Equal(t, []string{"Read .docx"}, w.next("Find in Drive", 0))
	assert.Equal(t, []string{"In Drive?"}, w.next("Read .docx", 0))
	assert.Equal(t, []string{"Update in Drive"}, w.next("In Drive?", 0))
	assert.Equal(t, []string{"Upload to Drive"}, w.next("In Drive?", 1))
	assert.Equal(t, "update", w.node(t, "Update in Drive").Parameters["operation"])
	assert.Equal(t, "upload", w.node(t, "Upload to Drive").Parameters["operation"])
	// Drive answers with only id and name unless asked for more; the card links webViewLink.
	assert.Equal(t, map[string]any{"fields": []any{"id", "name", "webViewLink"}}, w.node(t, "Update in Drive").Parameters["options"])
	assert.Equal(t, map[string]any{"simplifyOutput": false}, w.node(t, "Upload to Drive").Parameters["options"])
	assert.Equal(t, []string{"Report card"}, w.next("Update in Drive", 0))
	assert.Equal(t, []string{"Report card"}, w.next("Upload to Drive", 0))
}

func TestDailySendsTheSectionAndFailuresToTelegram(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	send := w.node(t, "Send report")
	assert.Equal(t, "n8n-nodes-base.telegram", send.Type)
	assert.Equal(t, []string{"Send report"}, w.next("Report card", 0))
	assert.Equal(t, "={{ $json.text }}", send.Parameters["text"])
	assert.Contains(t, send.Credentials, "telegramApi")

	assert.Equal(t, []string{"No activity"}, w.next("Has events?", 1))
	assert.Contains(t, w.node(t, "No activity").Parameters["text"], "No Git activity today")
	for _, name := range []string{"Pull log repo", "Load day", "Check answer", "Commit report", "Convert to .docx"} {
		assert.Equal(t, "continueErrorOutput", w.node(t, name).OnError, name)
		assert.Equal(t, []string{"Report failure"}, w.next(name, 1), name)
	}
	for _, name := range []string{"Find in Drive", "Update in Drive", "Upload to Drive", "Read .docx"} {
		assert.Equal(t, "continueRegularOutput", w.node(t, name).OnError, "%s: a Drive failure still sends the report", name)
	}
}
