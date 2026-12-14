package n8n_test

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dtconfig "github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/test/fixtures"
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

// devtrackCall matches a command that runs the devtrack binary.
var devtrackCall = regexp.MustCompile(`config\.devtrack\b|(^|[\s;&|("=])devtrack\s`)

func TestNoWorkflowRunsDevtrack(t *testing.T) {
	t.Parallel()
	for _, name := range workflowFiles {
		w := load(t, name)
		assert.NotContains(t, string(w.raw), "DEVTRACK_BIN", name)
		for _, n := range w.ofType("n8n-nodes-base.executeCommand") {
			cmd, _ := n.Parameters["command"].(string)
			assert.NotRegexp(t, devtrackCall, cmd, "%s: %s", name, n.Name)
		}
	}
}

// driveCopy is the Drive copy of the report file of 2026-12-01 in a format.
type driveCopy struct{ name, mime string }

// weekName is the report file name of 2026-12-01 without its extension.
const weekName = "2026_W49_Nov_30-Dec_04"

var driveCopies = map[string]driveCopy{
	"docx": {weekName + ".docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
	"pdf":  {weekName + ".pdf", "application/pdf"},
	"odt":  {weekName + ".odt", "application/vnd.oasis.opendocument.text"},
	"rtf":  {weekName + ".rtf", "application/rtf"},
	"html": {weekName + ".html", "text/html"},
	"txt":  {weekName + ".txt", "text/plain"},
	"gdoc": {weekName, "application/vnd.google-apps.document"},
	"md":   {weekName + ".md", "text/markdown"},
}

const googleDoc = "application/vnd.google-apps.document"

// driveDir returns a log repo with the report file of 2026-12-01 and the
// report.toml toml, and the nodes that ran before Drive file.
func driveDir(t *testing.T, toml []byte) (string, map[string][]map[string]any) {
	t.Helper()
	c := reportCase{day: "2026-12-01"}
	s := settings(t, "weekly-days")
	s["report.toml"] = toml
	path := "logs/2026/" + weekName + ".md"
	dir := logRepo(t, c, s, "")
	writeFile(t, dir, path, []byte("# Week 49\n\n## Tuesday - Dec_01\n\n- Shipped it\n"))
	nodes := withConfig(dir)
	nodes["Config"][0]["config"].(map[string]any)["driveFolderId"] = "folder-1"
	nodes["Check answer"] = []map[string]any{{"done": true, "day": c.day, "path": path}}
	return dir, nodes
}

// publishedToml returns the report.toml devtrack publishes with format.
func publishedToml(t *testing.T, format string) []byte {
	t.Helper()
	f, err := report.LoadFormat(report.FormatWeeklyDays, nil)
	require.NoError(t, err)
	s, err := report.Merger{Format: f}.Settings(f.Filename, format)
	require.NoError(t, err)
	return s["report.toml"]
}

// multipart returns the JSON metadata and the content of a Drive multipart
// upload body.
func multipart(t *testing.T, contentType, body string) (map[string]any, string) {
	t.Helper()
	_, boundary, ok := strings.Cut(contentType, "multipart/related; boundary=")
	require.True(t, ok, contentType)
	parts := strings.Split(body, "--"+boundary)
	require.Len(t, parts, 4, body)
	assert.Equal(t, "--", parts[3])
	_, meta, _ := strings.Cut(parts[1], "\r\n\r\n")
	head, content, _ := strings.Cut(parts[2], "\r\n\r\n")
	assert.Contains(t, head, "Content-Type: text/html; charset=UTF-8")
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSuffix(meta, "\r\n")), &m))
	return m, strings.TrimSuffix(content, "\r\n")
}

func TestDailyMakesTheDriveCopyInTheFormatOfTheReportSettings(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	require.Len(t, driveCopies, len(dtconfig.DriveFormats))
	assert.Equal(t, []string{"Drive file"}, w.next("Commit report", 0))
	assert.Equal(t, []string{"Find in Drive"}, w.next("Drive file", 0))
	assert.Equal(t, []string{"Drive failed"}, w.next("Drive file", 1), "a Drive copy it cannot make still sends the card")
	assert.Equal(t, []string{"Markdown as is?"}, w.next("Find in Drive", 0))
	assert.Equal(t, []string{"Markdown file"}, w.next("Markdown as is?", 0))
	assert.Equal(t, []string{"To HTML"}, w.next("Markdown as is?", 1))
	assert.Equal(t, []string{"In Drive?"}, w.next("Markdown file", 0))
	assert.Equal(t, []string{"Google Doc request"}, w.next("To HTML", 0))
	assert.Equal(t, []string{"Upload as Google Doc"}, w.next("Google Doc request", 0))
	assert.Equal(t, []string{"Keep Google Doc?"}, w.next("Upload as Google Doc", 0))
	assert.Equal(t, []string{"Report card"}, w.next("Keep Google Doc?", 0))
	assert.Equal(t, []string{"Export"}, w.next("Keep Google Doc?", 1))
	assert.Equal(t, []string{"In Drive?"}, w.next("Export", 0))

	for _, format := range dtconfig.DriveFormats {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			want := driveCopies[format]
			_, nodes := driveDir(t, publishedToml(t, format))

			res := runCode(t, w, "Drive file", codeRun{Items: []map[string]any{{"exitCode": 0, "stdout": "", "stderr": ""}}, Nodes: nodes, Strict: true})

			require.Len(t, res.Out, 1)
			file := res.Out[0]
			assert.Equal(t, format, file["format"])
			assert.Equal(t, want.name, file["name"])
			assert.Equal(t, want.mime, file["mime"])
			assert.Equal(t, "# Week 49\n\n## Tuesday - Dec_01\n\n- Shipped it\n", file["markdown"])
			query := "name = '" + want.name + "'"
			if format == "gdoc" {
				query += " and mimeType = '" + googleDoc + "'"
			}
			assert.Equal(t, query, file["query"])
			nodes["Drive file"] = res.Out
			nodes["Find in Drive"] = []map[string]any{{}}

			if format == "md" {
				require.True(t, ifTrue(t, w, "Markdown as is?", map[string]any{}, nodes), "md uploads the report file")
				md := runCode(t, w, "Markdown file", codeRun{Items: []map[string]any{{}}, Nodes: nodes})
				require.Len(t, md.Binary, 1)
				data := md.Binary[0]["data"]
				assert.Equal(t, want.name, data["fileName"])
				assert.Equal(t, want.mime, data["mimeType"])
				b, err := base64.StdEncoding.DecodeString(data["data"].(string))
				require.NoError(t, err)
				assert.Equal(t, file["markdown"], string(b))
				return
			}
			require.False(t, ifTrue(t, w, "Markdown as is?", map[string]any{}, nodes), "%s goes through Google", format)
			req := runCode(t, w, "Google Doc request", codeRun{Items: []map[string]any{{"html": "<h1>Week 49</h1>"}}, Nodes: nodes})
			require.Len(t, req.Out, 1)
			assert.Equal(t, "POST", req.Out[0]["method"])
			assert.Equal(t, "https://www.googleapis.com/upload/drive/v3/files?uploadType=multipart&supportsAllDrives=true&fields=id,name,webViewLink", req.Out[0]["url"])
			meta, content := multipart(t, req.Out[0]["contentType"].(string), req.Out[0]["body"].(string))
			assert.Equal(t, "<h1>Week 49</h1>", content)
			name := want.name + " (converting)"
			if format == "gdoc" {
				name = want.name
			}
			assert.Equal(t, map[string]any{"name": name, "mimeType": googleDoc, "parents": []any{"folder-1"}}, meta)

			keep := ifTrue(t, w, "Keep Google Doc?", map[string]any{"id": "doc-1"}, nodes)
			assert.Equal(t, format == "gdoc", keep)
			if !keep {
				export := w.node(t, "Export").Parameters["options"].(map[string]any)
				conversion := export["googleFileConversion"].(map[string]any)["conversion"].(map[string]any)
				assert.Equal(t, want.mime, evalExpr(t, conversion["docsToFormat"].(string), nil, nodes))
				assert.Equal(t, want.name, evalExpr(t, export["fileName"].(string), nil, nodes))
			}
		})
	}
}

func TestDailyUpdatesAKeptGoogleDocInPlace(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	_, nodes := driveDir(t, publishedToml(t, "gdoc"))
	file := runCode(t, w, "Drive file", codeRun{Items: []map[string]any{{}}, Nodes: nodes})
	nodes["Drive file"] = file.Out
	nodes["Find in Drive"] = []map[string]any{{"id": "doc-1", "name": weekName}}

	req := runCode(t, w, "Google Doc request", codeRun{Items: []map[string]any{{"html": "<p>x</p>"}}, Nodes: nodes})

	require.Len(t, req.Out, 1)
	assert.Equal(t, "PATCH", req.Out[0]["method"])
	assert.Equal(t, "https://www.googleapis.com/upload/drive/v3/files/doc-1?uploadType=multipart&supportsAllDrives=true&fields=id,name,webViewLink", req.Out[0]["url"])
	meta, content := multipart(t, req.Out[0]["contentType"].(string), req.Out[0]["body"].(string))
	assert.Empty(t, meta)
	assert.Equal(t, "<p>x</p>", content)
}

func TestDailyMakesADocxCopyForReportSettingsWithoutADriveFormat(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	_, nodes := driveDir(t, fixtures.V1(t, "devtrack/report.toml"))

	res := runCode(t, w, "Drive file", codeRun{Items: []map[string]any{{}}, Nodes: nodes})

	require.Len(t, res.Out, 1)
	assert.Equal(t, "docx", res.Out[0]["format"])
	assert.Equal(t, weekName+".docx", res.Out[0]["name"], "the name earlier versions gave the copy")
}

func TestDailyRefusesADriveFormatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	_, nodes := driveDir(t, publishedToml(t, "word"))

	res := tryCode(t, w, "Drive file", codeRun{Items: []map[string]any{{}}, Nodes: nodes})

	assert.Contains(t, res.Error, `the Drive format "word" is not one this workflow knows`)
}

func TestDailyDriveNodesUseGoogleDrive(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	drive := w.ofType("n8n-nodes-base.googleDrive")
	require.Len(t, drive, 6, "find, export, remove, trash, update and upload")
	for _, n := range drive {
		assert.Contains(t, n.Credentials, "googleDriveOAuth2Api", n.Name)
		assert.NotEmpty(t, n.OnError, "%s: a Drive failure still sends the report", n.Name)
	}
	find := w.node(t, "Find in Drive")
	assert.Equal(t, "query", find.Parameters["searchMethod"])
	assert.Equal(t, "={{ $('Drive file').first().json.query }}", find.Parameters["queryString"])
	assert.True(t, find.AlwaysOutputData, "a week without its copy still uploads one")

	md := w.node(t, "To HTML")
	assert.Equal(t, "n8n-nodes-base.markdown", md.Type)
	assert.Equal(t, "markdownToHtml", md.Parameters["mode"])
	assert.Equal(t, "={{ $('Drive file').first().json.markdown }}", md.Parameters["markdown"])
	assert.Equal(t, "html", md.Parameters["destinationKey"])

	up := w.node(t, "Upload as Google Doc")
	assert.Equal(t, "n8n-nodes-base.httpRequest", up.Type)
	assert.Equal(t, "predefinedCredentialType", up.Parameters["authentication"])
	assert.Equal(t, "googleDriveOAuth2Api", up.Parameters["nodeCredentialType"])
	assert.Contains(t, up.Credentials, "googleDriveOAuth2Api")

	assert.Equal(t, "download", w.node(t, "Export").Parameters["operation"])
	remove := w.node(t, "Remove Google Doc")
	assert.Equal(t, "deleteFile", remove.Parameters["operation"])
	assert.Equal(t, map[string]any{"deletePermanently": true}, remove.Parameters["options"])
	assert.Equal(t, "={{ $('Upload as Google Doc').first(0).json.id }}", remove.Parameters["fileId"].(map[string]any)["value"])

	assert.Equal(t, []string{"Update in Drive"}, w.next("In Drive?", 0))
	assert.Equal(t, []string{"Upload to Drive"}, w.next("In Drive?", 1))
	assert.Equal(t, "update", w.node(t, "Update in Drive").Parameters["operation"])
	assert.Equal(t, "upload", w.node(t, "Upload to Drive").Parameters["operation"])
	assert.Equal(t, "={{ $('Drive file').first().json.name }}", w.node(t, "Upload to Drive").Parameters["name"])
	// Drive answers with only id and name unless asked for more; the card links webViewLink.
	assert.Equal(t, map[string]any{"fields": []any{"id", "name", "webViewLink"}}, w.node(t, "Update in Drive").Parameters["options"])
	assert.Equal(t, map[string]any{"simplifyOutput": false}, w.node(t, "Upload to Drive").Parameters["options"])
	assert.Equal(t, []string{"Temp Doc?"}, w.next("Update in Drive", 0))
	assert.Equal(t, []string{"Temp Doc?"}, w.next("Upload to Drive", 0))
}

// driveSteps are the steps of the Drive copy, in the order they run.
var driveSteps = []string{
	"Drive file", "Find in Drive", "Markdown file", "To HTML", "Google Doc request",
	"Upload as Google Doc", "Export", "Update in Drive", "Upload to Drive",
}

// reachable returns the nodes any output of from leads to, from included.
func (w workflow) reachable(from string) map[string]bool {
	seen := map[string]bool{from: true}
	for queue := []string{from}; len(queue) > 0; queue = queue[1:] {
		for _, out := range w.Connections[queue[0]]["main"] {
			for _, c := range out {
				if !seen[c.Node] {
					seen[c.Node] = true
					queue = append(queue, c.Node)
				}
			}
		}
	}
	return seen
}

func TestDailyStopsTheDriveCopyAtTheFirstFailedStep(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	after := w.reachable("Drive failed")
	assert.True(t, after["Send report"], "a failed Drive copy still sends the card")
	for _, step := range driveSteps {
		assert.Equal(t, "continueErrorOutput", w.node(t, step).OnError, step)
		assert.Equal(t, []string{"Drive failed"}, w.next(step, 1), step)
		assert.False(t, after[step], "%s runs after a failed Drive step", step)
	}

	failed := w.node(t, "Drive failed")
	assert.Equal(t, "n8n-nodes-base.code", failed.Type)
	assert.Empty(t, failed.OnError)
	for name, err := range map[string]any{"Code node": "no <file>", "Drive node": map[string]any{"message": "reconnect"}} {
		res := runCode(t, w, "Drive failed", codeRun{Items: []map[string]any{{"error": err}}})
		require.Len(t, res.Out, 1, name)
		assert.Equal(t, err, res.Out[0]["error"], name)
	}
}

// TestDailyReadsDriveStepsByTheirOutputAfterAFailure checks that the nodes after
// Drive failed read a Drive step's regular output: n8n's .first() otherwise
// takes the output closest to the reading node, here the error output.
func TestDailyReadsDriveStepsByTheirOutputAfterAFailure(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	for name := range w.reachable("Drive failed") {
		b, err := json.Marshal(w.node(t, name).Parameters)
		require.NoError(t, err)
		for _, step := range driveSteps {
			assert.NotContains(t, string(b), "$('"+step+"').first()", "%s reads %s", name, step)
		}
	}
}

func TestDailyDriveFailedNamesTheStep(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	for _, step := range driveSteps {
		res := runCode(t, w, "Drive failed", codeRun{Items: []map[string]any{{"error": "reconnect"}}, PrevNode: step})
		assert.Equal(t, []map[string]any{{"error": "reconnect", "step": step}}, res.Out, step)
	}
}

func TestDailyRemovesTheTemporaryGoogleDocOrTrashesIt(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	made := map[string][]map[string]any{"Upload as Google Doc": {{"id": "doc-1", "name": weekName + ".docx (converting)"}}}
	for format, want := range map[string]bool{"docx": true, "pdf": true, "md": false} {
		nodes := maps.Clone(made)
		nodes["Drive file"] = []map[string]any{{"format": format}}
		if format == "md" {
			delete(nodes, "Upload as Google Doc")
		}
		assert.Equal(t, want, ifTrue(t, w, "Temp Doc?", map[string]any{}, nodes), format)
	}
	assert.Equal(t, []string{"Temp Doc?"}, w.next("Drive failed", 0))
	assert.Equal(t, []string{"Remove Google Doc"}, w.next("Temp Doc?", 0))
	assert.Equal(t, []string{"Report card"}, w.next("Temp Doc?", 1))

	remove := w.node(t, "Remove Google Doc")
	assert.Equal(t, "continueErrorOutput", remove.OnError)
	assert.Equal(t, []string{"Drive result"}, w.next("Remove Google Doc", 0))
	assert.Equal(t, []string{"Trash Google Doc"}, w.next("Remove Google Doc", 1), "a Doc it may not delete is trashed")
	trash := w.node(t, "Trash Google Doc")
	assert.Equal(t, "n8n-nodes-base.googleDrive", trash.Type)
	assert.Equal(t, "deleteFile", trash.Parameters["operation"])
	assert.Empty(t, trash.Parameters["options"], "moved to the trash, not deleted")
	assert.Equal(t, remove.Parameters["fileId"], trash.Parameters["fileId"])
	assert.Equal(t, "continueRegularOutput", trash.OnError)
	assert.Equal(t, []string{"Drive result"}, w.next("Trash Google Doc", 0))
	assert.Equal(t, []string{"Report card"}, w.next("Drive result", 0))
}

func TestDailyRemovesTheTemporaryGoogleDocAfterALaterStepFailed(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	// ran lists the nodes that ran before each step, in md and in the other formats.
	ran := map[string][2][]string{
		"Drive file":           {nil, nil},
		"Find in Drive":        {{"Drive file"}, {"Drive file"}},
		"Markdown file":        {{"Drive file", "Find in Drive"}, nil},
		"To HTML":              {nil, {"Drive file", "Find in Drive"}},
		"Google Doc request":   {nil, {"Drive file", "Find in Drive", "To HTML"}},
		"Upload as Google Doc": {nil, {"Drive file", "Find in Drive", "To HTML", "Google Doc request"}},
		"Export":               {nil, {"Drive file", "Find in Drive", "To HTML", "Google Doc request", "Upload as Google Doc"}},
		"Update in Drive":      {{"Drive file", "Find in Drive", "Markdown file"}, {"Drive file", "Find in Drive", "To HTML", "Google Doc request", "Upload as Google Doc", "Export"}},
		"Upload to Drive":      {{"Drive file", "Find in Drive", "Markdown file"}, {"Drive file", "Find in Drive", "To HTML", "Google Doc request", "Upload as Google Doc", "Export"}},
	}
	outputs := map[string]map[string]any{
		"Find in Drive":        {},
		"Markdown file":        {},
		"To HTML":              {"html": "<p>x</p>"},
		"Google Doc request":   {"method": "POST"},
		"Upload as Google Doc": {"id": "doc-1", "name": weekName + ".docx (converting)"},
		"Export":               {},
	}
	require.Len(t, ran, len(driveSteps))
	for _, format := range []string{"md", "docx", "pdf", "gdoc"} {
		for _, step := range driveSteps {
			before := ran[step][1]
			if format == "md" {
				before = ran[step][0]
			}
			if step != "Drive file" && before == nil || format == "gdoc" && slices.Contains(before, "Upload as Google Doc") {
				continue // the step does not run in this format
			}
			nodes := map[string][]map[string]any{}
			for _, name := range before {
				nodes[name] = []map[string]any{outputs[name]}
			}
			if slices.Contains(before, "Drive file") {
				nodes["Drive file"] = []map[string]any{{"format": format}}
			}
			failed := map[string]any{"error": "reconnect", "step": step}
			want := format != "md" && slices.Contains(before, "Upload as Google Doc")
			assert.Equal(t, want, ifTrue(t, w, "Temp Doc?", failed, nodes), "%s, %s failed", format, step)
		}
	}
}

func TestDailyDriveResultTellsATemporaryDocLeftBehind(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	updated := map[string]any{"id": "f1", "name": weekName + ".docx", "webViewLink": "https://drive.example.com/f1"}
	failed := map[string]any{"error": map[string]any{"message": "Invalid identifier"}, "step": "Export"}
	tempDoc := weekName + ".docx (converting)"
	removed := map[string]any{"success": true}
	notRemoved := map[string]any{"error": map[string]any{"message": "forbidden"}}
	tests := map[string]struct {
		in, copied, want map[string]any
	}{
		"removed, copied":     {removed, updated, updated},
		"left behind, copied": {notRemoved, updated, merged(updated, map[string]any{"tempDoc": tempDoc})},
		"removed, failed":     {removed, failed, failed},
		"left behind, failed": {notRemoved, failed, merged(failed, map[string]any{"tempDoc": tempDoc})},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			nodes := map[string][]map[string]any{
				"Temp Doc?":            {tt.copied},
				"Upload as Google Doc": {{"id": "doc-1", "name": tempDoc}},
			}
			res := runCode(t, w, "Drive result", codeRun{Items: []map[string]any{tt.in}, Nodes: nodes})
			assert.Equal(t, []map[string]any{tt.want}, res.Out)
		})
	}
}

// merged returns a copy of a with the keys of b set.
func merged(a, b map[string]any) map[string]any {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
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
	for _, name := range []string{"Pull log repo", "Load day", "Check answer", "Commit report"} {
		assert.Equal(t, "continueErrorOutput", w.node(t, name).OnError, name)
		assert.Equal(t, []string{"Report failure"}, w.next(name, 1), name)
	}
	for _, name := range []string{"Drive file", "To HTML", "Google Doc request", "Markdown file"} {
		assert.NotEmpty(t, w.node(t, name).OnError, "%s: a Drive failure still sends the report", name)
	}
}
