package n8n_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // the tests use Asia/Jakarta on any machine

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dtconfig "github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
)

// answer is a fake LLM's answer to a user prompt.
type answer func(prompt string) (string, error)

// scripted is a fake LLM that gives its answers in turn and records the calls.
type scripted struct {
	answers []answer
	calls   [][2]string // system and user prompt
}

func (s *scripted) Complete(_ context.Context, system, prompt string) (string, error) {
	s.calls = append(s.calls, [2]string{system, prompt})
	return s.answers[len(s.calls)-1](prompt)
}

// data returns the plain section at the end of a user prompt.
func data(prompt string) string {
	_, plain, _ := strings.Cut(prompt, "\nData:\n\n")
	plain, _, _ = strings.Cut(plain, "\n\nYour last answer was rejected:")
	return plain
}

var (
	// dataOnly answers with the plain section, dropping hand-written lines.
	dataOnly answer = func(p string) (string, error) { return data(p), nil }
	// titled names the app task, as a model would.
	titled answer = func(p string) (string, error) {
		return strings.Replace(data(p), "\n- app\n", "\n- Login redirect fix\n", 1), nil
	}
	// keepAll answers with the data, then the current section's lines.
	keepAll answer = func(p string) (string, error) {
		_, current, _ := strings.Cut(p, "Current section:\n\n")
		current, _, _ = strings.Cut(current, "\nData:\n\n")
		_, body, _ := strings.Cut(current, "\n")
		return data(p) + "\n" + body, nil
	}
	// unknownURL adds a link that is in neither section.
	unknownURL answer = func(p string) (string, error) {
		return data(p) + "- [docs](https://example.com/unknown)\n", nil
	}
	failing answer = func(string) (string, error) { return "", errors.New("llm: 503 Service Unavailable") }
	// extraHeading adds a section heading of its own.
	extraHeading answer = func(p string) (string, error) { return data(p) + "\n### Notes\n\n- Pairing\n", nil }
	// inventedBlockers adds a Blockers section the data does not have.
	inventedBlockers answer = func(p string) (string, error) {
		return data(p) + "\n**🚧 Blockers**\n\n- Waiting on QA\n", nil
	}
	// changedMeta drops a request's checks from its meta line.
	changedMeta answer = func(p string) (string, error) { return strings.Replace(data(p), ", checks passing", "", 1), nil }
	// quotesChanges quotes a changed line and names a path of the changes.
	quotesChanges answer = func(p string) (string, error) {
		return data(p) + "- Changed internal/web/login.go to run http.Redirect(w, r, next, http.StatusFound)\n", nil
	}
)

// reportCase is a day merged by local mode and by the n8n workflow.
type reportCase struct {
	name     string
	format   string
	language string
	day      string
	local    []string // events/ fixtures the workstation pushed, in DD.jsonl
	changes  string   // n8n fixture of the requests the lookup found, in DD.changes.json
	remote   []string // n8n/ fixtures of /add notes, in DD.remote.jsonl
	diffs    string   // n8n fixture of the commit changes, in DD.diffs.jsonl
	existing string   // n8n fixture holding the report file, if any
	answers  []answer
	fallback bool
}

var jakarta = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		panic(err)
	}
	return loc
}()

// dayLines returns the lines of b whose event belongs to day in the
// workstation's zone, as the store files them, and every line that is not
// an event, for the readers to skip.
func dayLines(t *testing.T, b []byte, day string) []byte {
	t.Helper()
	var out bytes.Buffer
	for line := range strings.Lines(string(b)) {
		var e event.Event
		if json.Unmarshal([]byte(line), &e) != nil || e.FileTime().In(jakarta).Format(time.DateOnly) == day {
			out.WriteString(line)
		}
	}
	return out.Bytes()
}

// eventFiles returns c's day file contents: what the workstation pushed and
// what /add wrote in n8n.
func eventFiles(t *testing.T, c reportCase) (local, remote []byte) {
	t.Helper()
	for _, path := range c.local {
		local = append(local, dayLines(t, fixtures.Events(t, path), c.day)...)
	}
	for _, path := range c.remote {
		remote = append(remote, dayLines(t, fixtures.N8nFile(t, path), c.day)...)
	}
	return local, remote
}

// settings returns the .devtrack/ files local mode publishes for format.
func settings(t *testing.T, format string) map[string][]byte {
	t.Helper()
	f, err := report.LoadFormat(format, nil)
	require.NoError(t, err)
	prompt, err := report.LoadPrompt("")
	require.NoError(t, err)
	s, err := report.Merger{Format: f, Prompt: prompt}.Settings(f.Filename, dtconfig.DriveDocx)
	require.NoError(t, err)
	return s
}

// writeFile writes b to rel under dir, creating its directories.
func writeFile(t *testing.T, dir, rel string, b []byte) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, b, 0o644))
}

// changeRecords returns the records of the n8n change records fixture at path.
func changeRecords(t *testing.T, path string) []logrepo.Change {
	t.Helper()
	var f struct {
		Changes []logrepo.Change `json:"changes"`
	}
	require.NoError(t, json.Unmarshal(fixtures.N8nFile(t, path), &f))
	return f.Changes
}

// lookupResult returns the requests of c's change records as the lookup
// found them, in the order devtrack recorded them.
func lookupResult(t *testing.T, c reportCase) []host.Change {
	t.Helper()
	if c.changes == "" {
		return nil
	}
	var out []host.Change
	for _, r := range changeRecords(t, c.changes) {
		out = append(out, host.Change{
			Number: r.Number, Title: r.Title, State: r.State, URL: r.URL, Pipeline: r.Pipeline, Project: r.Project,
			Branch: host.Branch{Remote: r.Remote, Name: r.Branch}, Role: r.Role, Approved: r.Approved,
		})
	}
	return out
}

// localMode merges the day as devtrack daily does in local mode, from the
// events of every file in one store day, and returns the summary, the fake
// LLM's calls and the report settings it publishes to .devtrack/.
func localMode(t *testing.T, c reportCase) (pipeline.Summary, *scripted, map[string][]byte) {
	t.Helper()
	return localModeIn(t, c, t.TempDir())
}

// localModeIn merges the day as localMode does, in the log repo dir, which
// gets the existing report file of c, if any.
func localModeIn(t *testing.T, c reportCase, dir string) (pipeline.Summary, *scripted, map[string][]byte) {
	t.Helper()
	date, err := time.ParseInLocation(time.DateOnly, c.day, jakarta)
	require.NoError(t, err)
	st := store.New(platform.Paths{Data: t.TempDir(), State: t.TempDir()}, jakarta)
	local, remote := eventFiles(t, c)
	require.NoError(t, os.MkdirAll(filepath.Dir(st.Path(date)), 0o755))
	require.NoError(t, os.WriteFile(st.Path(date), append(local, remote...), 0o644))
	evs, err := st.Day(context.Background(), date)
	require.NoError(t, err)
	if c.diffs != "" {
		require.NoError(t, os.WriteFile(st.DiffsPath(date), fixtures.N8nFile(t, c.diffs), 0o644))
	}
	changes, err := st.Diffs(context.Background(), date)
	require.NoError(t, err)

	f, err := report.LoadFormat(c.format, nil)
	require.NoError(t, err)
	prompt, err := report.LoadPrompt("")
	require.NoError(t, err)
	fake := &scripted{answers: c.answers}
	rep := pipeline.Reporter{
		Merger: report.Merger{Format: f, LLM: fake, Prompt: prompt, Language: c.language},
		Dir:    dir, Filename: f.Filename,
	}
	if c.existing != "" {
		name, err := report.RenderFilename(f.Filename, date)
		require.NoError(t, err)
		writeFile(t, rep.Dir, name, fixtures.N8nFile(t, c.existing))
	}
	day := pipeline.BuildDay(date, evs, lookupResult(t, c))
	day.Diffs = changes
	sum, err := rep.Merge(context.Background(), day)
	require.NoError(t, err)
	settings, err := rep.Settings()
	require.NoError(t, err)
	return sum, fake, settings
}

// logRepo returns a log repo as devtrack pushes it in remote mode for c: the
// day's events and change records files, the settings in .devtrack/ and the
// existing report.
func logRepo(t *testing.T, c reportCase, settings map[string][]byte, reportPath string) string {
	t.Helper()
	dir := t.TempDir()
	base := "events/" + strings.ReplaceAll(c.day, "-", "/")
	local, remote := eventFiles(t, c)
	if local != nil {
		writeFile(t, dir, base+".jsonl", local)
	}
	if remote != nil {
		writeFile(t, dir, base+".remote.jsonl", remote)
	}
	if c.changes != "" {
		writeFile(t, dir, base+".changes.json", fixtures.N8nFile(t, c.changes))
	}
	if c.diffs != "" {
		writeFile(t, dir, base+".diffs.jsonl", fixtures.N8nFile(t, c.diffs))
	}
	for name, b := range settings {
		writeFile(t, dir, ".devtrack/"+name, b)
	}
	if c.existing != "" {
		writeFile(t, dir, reportPath, fixtures.N8nFile(t, c.existing))
	}
	return dir
}

// llmReply is the HTTP Request node's output for a fake LLM answer.
func llmReply(text string, err error) map[string]any {
	if err != nil {
		return map[string]any{"error": map[string]any{"message": err.Error()}}
	}
	return map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": text}}}}
}

// loadDay is Load day's run for day on the log repo at dir, as the workflow
// hands it on: Pull log repo's result as its input, the day from Once a day.
func loadDay(dir, day string) codeRun {
	nodes := withConfig(dir)
	nodes["Once a day"] = []map[string]any{{"day": day, "fallback": false, "rerun": false}}
	return codeRun{Items: []map[string]any{{"exitCode": 0, "stdout": "", "stderr": ""}}, Nodes: nodes, Strict: true}
}

// remoteMode runs the daily workflow's report nodes on dir, asking the
// answers in turn, and returns Check answer's last output and its prompts.
func remoteMode(t *testing.T, w workflow, dir string, c reportCase) (map[string]any, []string) {
	t.Helper()
	in := loadDay(dir, c.day)
	nodes := in.Nodes
	load := runCode(t, w, "Load day", in)
	require.Len(t, load.Out, 1)
	nodes["Load day"] = load.Out
	prompt, _ := load.Out[0]["user"].(string)
	prompts := []string{prompt}
	for i, a := range c.answers {
		res := runCode(t, w, "Check answer", codeRun{Items: []map[string]any{llmReply(a(prompt))}, Nodes: nodes, RunIndex: i})
		require.Len(t, res.Out, 1)
		if res.Out[0]["retry"] != true {
			return res.Out[0], prompts
		}
		prompt, _ = res.Out[0]["user"].(string)
		prompts = append(prompts, prompt)
	}
	require.Fail(t, "Check answer asked more often than local mode")
	return nil, nil
}

func TestDailyMakesTheSameReportAsLocalMode(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	local, remote := []string{"day.input.jsonl"}, []string{"add.golden.jsonl"}
	requests := []string{"requests.input.jsonl"}
	cases := []reportCase{
		{name: "new weekly file", format: "weekly-days", day: "2026-12-01", local: local, remote: remote, answers: []answer{titled}},
		{name: "daily file in another language", format: "daily", language: "Bahasa Indonesia", day: "2026-12-01",
			local: local, remote: remote, answers: []answer{dataOnly}},
		{name: "hand-written lines kept by the fallback", format: "weekly-days", day: "2026-12-01", local: local, remote: remote,
			existing: "report.input.md", answers: []answer{dataOnly, dataOnly}, fallback: true},
		{name: "rejected answer asked again", format: "weekly-days", day: "2026-12-01", local: local, remote: remote,
			existing: "report.input.md", answers: []answer{unknownURL, keepAll}},
		{name: "LLM error falls back", format: "weekly-days", day: "2026-12-01", local: local, remote: remote,
			existing: "report.input.md", answers: []answer{failing}, fallback: true},
		{name: "remote notes only, inserted in date order", format: "weekly-days", day: "2026-12-02",
			remote: remote, existing: "report.input.md", answers: []answer{dataOnly}},
		{name: "last day inserted before a setext heading", format: "weekly-days", day: "2026-12-04",
			remote: remote, existing: "report.input.md", answers: []answer{dataOnly}},
		// Requests merged, opened, failing or running; off their repo's remote, of a
		// remote two repos share, of no or an unknown repo matched by URL, of a repo
		// without events; a branch with no request and a skipped host.
		{name: "requests with statuses and links", format: "weekly-days", day: "2026-12-03",
			local: requests, changes: "changes.input.json", existing: "report.input.md", answers: []answer{keepAll}},
		{name: "requests in a daily file", format: "daily", language: "Bahasa Indonesia", day: "2026-12-03",
			local: requests, changes: "changes.input.json", answers: []answer{unknownURL, keepAll}},
		{name: "requests kept by the fallback", format: "weekly-days", day: "2026-12-03",
			local: requests, changes: "changes.input.json", answers: []answer{failing}, fallback: true},
		{name: "an extra heading asked again", format: "weekly-days", day: "2026-12-03",
			local: requests, changes: "changes.input.json", answers: []answer{extraHeading, dataOnly}},
		{name: "an invented Blockers section and a changed meta line fall back", format: "weekly-days", day: "2026-12-03",
			local: requests, changes: "changes.input.json", answers: []answer{inventedBlockers, changedMeta}, fallback: true},
		// The user's own requests: one under a repo with events by its URL, one by
		// its recorded repo, two of projects without events, one only reviewed, and
		// one approved in a repo with the user's own commits, kept apart from them.
		{name: "the user's own requests", format: "weekly-days", day: "2026-12-03",
			local: requests, changes: "mine.input.json", answers: []answer{dataOnly}},
		{name: "checkouts left out", format: "weekly-days", day: "2026-12-04",
			local: []string{"checkouts.input.jsonl"}, answers: []answer{dataOnly}},
		// Notes without a range, one added just before midnight UTC and one corrected
		// later, timed by when they were added in the configured zone; blockers and
		// next items only by their range; one whose range was removed by its old start.
		{name: "notes timed by when they were added", format: "weekly-days", day: "2026-12-07",
			local: []string{"notes.input.jsonl"}, answers: []answer{dataOnly}},
		{name: "commit changes given as context", format: "weekly-days", day: "2026-12-01", local: local, remote: remote,
			diffs: "diffs.input.jsonl", answers: []answer{titled}},
		{name: "an answer quoting the changes asked again", format: "daily", day: "2026-12-01", local: local, remote: remote,
			diffs: "diffs.input.jsonl", answers: []answer{quotesChanges, titled}},
		{name: "an answer quoting the changes twice falls back", format: "weekly-days", day: "2026-12-01", local: local,
			remote: remote, diffs: "diffs.input.jsonl", answers: []answer{quotesChanges, quotesChanges}, fallback: true},
		{name: "a kept hand-written line naming a changed path", format: "weekly-days", day: "2026-12-01", local: local,
			remote: remote, diffs: "diffs.input.jsonl", existing: "report.input.md", answers: []answer{keepAll}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			sum, fake, settings := localMode(t, c)
			dir := logRepo(t, c, settings, sum.Path)

			out, prompts := remoteMode(t, w, dir, c)

			require.Len(t, prompts, len(fake.calls), "LLM calls")
			for i, call := range fake.calls {
				assert.Equal(t, call[1], prompts[i], "user prompt %d", i)
			}
			assert.Equal(t, sum.Path, out["path"])
			assert.Equal(t, string(sum.Section), out["section"])
			assert.Equal(t, c.fallback, out["fallback"])
			assert.Equal(t, sum.Fallback, out["fallback"])
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(sum.Path)))
			require.NoError(t, err)
			assert.Equal(t, string(sum.Doc), string(got))
		})
	}
}

func TestLoadDayGivesTheCommitChangesAsContext(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	c := reportCase{day: "2026-12-01", local: []string{"day.input.jsonl"}, diffs: "diffs.input.jsonl"}
	dir := logRepo(t, c, settings(t, "weekly-days"), "")

	res := runCode(t, w, "Load day", loadDay(dir, c.day))

	require.Len(t, res.Out, 1)
	user, _ := res.Out[0]["user"].(string)
	assert.True(t, strings.HasPrefix(user, "Changes of the day's commits, as context for describing the work. "+
		"Never quote code, file paths or identifiers from them:\n\n"+
		`{"v":1,"repo":"app","sha":"0123456","mode":"lines","body":"Send users back to the page they asked for <after> signing in & out.","files":[`+
		`{"path":"internal/web/login.go","add":3,"del":1,"comments":1,"hunks":["@@ -40 +40,3 @@ func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {","-\thttp.Redirect(w, r, \"/\", http.StatusFound)","+\tnext := safeNext(r.FormValue(\"next\"))","+\thttp.Redirect(w, r, next, http.StatusFound)"]},`+
		`{"path":"go.sum","add":2,"del":0,"skipped":"lock file"},{"path":"README.md","add":1,"del":0,"skipped":"docs"}]}`+"\n"+
		`{"v":1,"repo":"web","sha":"89abcde","mode":"stats","body":"","files":[]}`+"\n\nCurrent section:"), user)
}

func TestCheckAnswerRejectsAnAnswerQuotingTheChanges(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	c := reportCase{format: "weekly-days", day: "2026-12-01", local: []string{"day.input.jsonl"}, diffs: "diffs.input.jsonl",
		answers: []answer{quotesChanges, titled}}
	dir := logRepo(t, c, settings(t, "weekly-days"), "")

	_, prompts := remoteMode(t, w, dir, c)

	require.Len(t, prompts, 2)
	assert.Contains(t, prompts[1], "Your last answer was rejected:\n"+
		`- quotes a changed line: "http.Redirect(w, r, next, http.StatusFound)"`+"\n"+
		`- names a file path: "internal/web/login.go"`+"\n")
}

func TestLoadDayRefusesCommitChangesOfANewerVersion(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	c := reportCase{day: "2026-12-01", local: []string{"day.input.jsonl"}}
	dir := logRepo(t, c, settings(t, "weekly-days"), "")
	writeFile(t, dir, "events/2026/12/01.diffs.jsonl", []byte(`{"v":2,"repo":"app","sha":"0123456"}`+"\n"))

	res := tryCode(t, w, "Load day", loadDay(dir, c.day))

	assert.Contains(t, res.Error, "update devtrack")
}

func TestLoadDayUsesThePublishedPrompt(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	c := reportCase{day: "2026-12-01", local: []string{"day.input.jsonl"}}
	s := settings(t, "weekly-days")
	s["prompt.md"] = []byte("A prompt of the user's own.\n")
	dir := logRepo(t, c, s, "")
	res := runCode(t, w, "Load day", loadDay(dir, c.day))
	assert.Equal(t, "A prompt of the user's own.\n", res.Out[0]["system"])
}

// TestLoadDayReadsAReportTomlWithTheDriveFormat reads the settings a newer
// devtrack publishes, with drive_format, as one without it.
func TestLoadDayReadsAReportTomlWithTheDriveFormat(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	c := reportCase{day: "2026-12-01", local: []string{"day.input.jsonl"}}
	without := settings(t, "weekly-days")
	without["report.toml"] = fixtures.V1(t, "devtrack/report.toml")
	want := runCode(t, w, "Load day", loadDay(logRepo(t, c, without, ""), c.day))
	for _, format := range dtconfig.DriveFormats {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			s := maps.Clone(without)
			s["report.toml"] = append(bytes.Clone(s["report.toml"]), "drive_format = '"+format+"'\n"...)

			res := runCode(t, w, "Load day", loadDay(logRepo(t, c, s, ""), c.day))

			assert.Equal(t, want.Out, res.Out)
		})
	}
}

func TestLoadDayReadsAVersion1LogRepo(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	dir := t.TempDir()
	writeFile(t, dir, "events/2026/12/01.jsonl", fixtures.V1(t, "events.jsonl"))
	writeFile(t, dir, "events/2026/12/01.changes.json", fixtures.V1(t, "changes.json"))
	for _, name := range []string{"prompt.md", "report.toml", "weekly-days/day.md.tmpl", "weekly-days/file.md.tmpl"} {
		writeFile(t, dir, ".devtrack/"+name, fixtures.V1(t, "devtrack/"+name))
	}

	res := runCode(t, w, "Load day", loadDay(dir, "2026-12-01"))

	require.Len(t, res.Out, 1)
	out := res.Out[0]
	assert.Equal(t, "logs/2026/2026_W49_Nov_30-Dec_04.md", out["path"])
	assert.Equal(t, "events/2026/12/01.generated.md", out["generated"])
	prompt, err := report.LoadPrompt("")
	require.NoError(t, err)
	assert.Equal(t, prompt, out["system"], "the current built-in prompt, not the earlier one")
	assert.Equal(t, "## Tuesday - Dec_01\n\n**✅ Done**\n\n- **shop** · shop · in progress · 09:30–11:45\n    - Add login form\n"+
		"- **Add login form** · merged, checks passing · [#12](https://gitlab.example.com/team/app/-/merge_requests/12)\n"+
		"- **Fix the header** · waiting for review · [#7](https://github.example.com/team/web/pull/7)\n", out["plain"])
}

// TestLoadDayAsksWithTheCurrentPromptForTheEarlierBuiltInOne reads a log
// repo that the earlier devtrack published its built-in templates to.
func TestLoadDayAsksWithTheCurrentPromptForTheEarlierBuiltInOne(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	current, err := report.LoadPrompt("")
	require.NoError(t, err)
	for name, c := range map[string]struct{ published, want string }{
		"the 1.0 prompt":             {string(fixtures.N8nFile(t, "prompt-1.0.input.md")), current},
		"a prompt of the user's own": {"A prompt of the user's own.\n", "A prompt of the user's own.\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFile(t, dir, "events/2026/12/01.jsonl", fixtures.V1(t, "events.jsonl"))
			for _, name := range []string{"report.toml", "weekly-days/day.md.tmpl", "weekly-days/file.md.tmpl"} {
				writeFile(t, dir, ".devtrack/"+name, fixtures.V1(t, "devtrack/"+name))
			}
			writeFile(t, dir, ".devtrack/prompt.md", []byte(c.published))

			res := runCode(t, w, "Load day", loadDay(dir, "2026-12-01"))

			require.Len(t, res.Out, 1)
			assert.Equal(t, c.want, res.Out[0]["system"])
		})
	}
}

func TestLoadDayWithoutEventsMakesNoReport(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	c := reportCase{day: "2026-12-03"}
	dir := logRepo(t, c, settings(t, "weekly-days"), "")
	res := runCode(t, w, "Load day", loadDay(dir, c.day))
	require.Len(t, res.Out, 1)
	assert.Equal(t, true, res.Out[0]["empty"])
}

func TestLoadDayIgnoresCheckouts(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	c := reportCase{day: "2026-12-04", local: []string{"checkouts.input.jsonl"}}
	dir := logRepo(t, c, settings(t, "weekly-days"), "")
	res := runCode(t, w, "Load day", loadDay(dir, c.day))
	require.Len(t, res.Out, 1)
	assert.Equal(t, "## Friday - Dec_04\n\n**✅ Done**\n\n- **app** · app · in progress · 09:30\n    - Add the x\n", res.Out[0]["plain"])
	assert.EqualValues(t, 1, res.Out[0]["events"])
}

func TestLoadDayWithOnlyCheckoutsMakesNoReport(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	c := reportCase{day: "2026-12-03", local: []string{"checkouts-only.input.jsonl"}}
	dir := logRepo(t, c, settings(t, "weekly-days"), "")
	res := runCode(t, w, "Load day", loadDay(dir, c.day))
	require.Len(t, res.Out, 1)
	assert.Equal(t, true, res.Out[0]["empty"])
}

func TestLoadDayRefusesWhatItCannotRender(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	c := reportCase{day: "2026-12-01", local: []string{"day.input.jsonl"}}
	published := settings(t, "weekly-days")
	for name, change := range map[string]func(map[string][]byte){
		"custom day template": func(s map[string][]byte) {
			s["weekly-days/day.md.tmpl"] = append([]byte("<!-- mine -->\n"), s["weekly-days/day.md.tmpl"]...)
		},
		"custom format": func(s map[string][]byte) {
			s["report.toml"] = bytes.ReplaceAll(s["report.toml"], []byte("weekly-days"), []byte("mine"))
		},
		"filename with template logic": func(s map[string][]byte) {
			s["report.toml"] = []byte("format = 'weekly-days'\nfilename = 'logs/{{if .Year}}x{{end}}.md'\n")
		},
		"no settings": func(s map[string][]byte) { clear(s) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := maps.Clone(published)
			change(s)
			dir := logRepo(t, c, s, "")
			res := tryCode(t, w, "Load day", loadDay(dir, c.day))
			assert.NotEmpty(t, res.Error)
		})
	}
}

func TestLoadDayRefusesChangeRecordsItCannotRead(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	for name, b := range map[string]string{
		"another version": `{"v":2,"day":"2026-12-03","changes":[]}`,
		"not JSON":        `{"v":1,`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := reportCase{day: "2026-12-03", local: []string{"requests.input.jsonl"}}
			dir := logRepo(t, c, settings(t, "weekly-days"), "")
			writeFile(t, dir, "events/2026/12/03.changes.json", []byte(b))
			res := tryCode(t, w, "Load day", loadDay(dir, c.day))
			assert.Contains(t, res.Error, "change records")
		})
	}
}

// TestChangeRecordsFixtureIsWhatDevtrackWrites pins the change records the
// report cases read to the file devtrack's log repo sync writes for them.
func TestChangeRecordsFixtureIsWhatDevtrackWrites(t *testing.T) {
	for _, name := range []string{"changes.input.json", "mine.input.json"} {
		t.Run(name, func(t *testing.T) {
			fixtures.IsolateGit(t)
			c := reportCase{day: "2026-12-03", local: []string{"requests.input.jsonl"}, changes: name}
			date, err := time.ParseInLocation(time.DateOnly, c.day, jakarta)
			require.NoError(t, err)
			paths := platform.Paths{Data: t.TempDir(), State: t.TempDir()}
			st := store.New(paths, jakarta)
			local, _ := eventFiles(t, c)
			writeFile(t, filepath.Dir(st.Path(date)), filepath.Base(st.Path(date)), local)
			remote := filepath.Join(t.TempDir(), "log.git")
			fixtures.Git(t, t.TempDir(), "init", "-q", "--bare", remote)
			dir := filepath.Join(t.TempDir(), "log")
			repo := logrepo.New(dtconfig.LogRepo{Path: dir, Remote: remote}, st, paths.State)
			records := changeRecords(t, c.changes)
			looked := []host.Branch{{Remote: "git@gitlab.example.com:team/api.git", Name: "chore/deps"}}
			for _, r := range records {
				looked = append(looked, host.Branch{Remote: r.Remote, Name: r.Branch})
			}
			repo.Changes = &logrepo.Changes{Day: date, Looked: looked, Records: records}

			require.NoError(t, repo.Write(context.Background(), date))

			got, err := os.ReadFile(filepath.Join(dir, "events", "2026", "12", "03.changes.json"))
			require.NoError(t, err)
			assert.Equal(t, string(fixtures.N8nFile(t, c.changes)), string(got))
		})
	}
}

// headerReview is the meeting's item in the report of 2026-12-03.
const headerReview = "- **Header review** · web · meeting · 16:00–16:30\n"

// addLine adds hand-written lines to the day's section in the report file at
// rel under dir: one under the heading, one under the meeting's item and one
// under app's commit "Add login form".
func addLine(t *testing.T, dir, rel, heading string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	edited := string(b)
	for _, add := range [][2]string{
		{heading + "\n\n", "- Called the bank about the sandbox\n\n"},
		{"\n" + headerReview, "    - Pairing with QA on the login flow\n"},
		{"    - Add login form\n", "        - Waiting on the design review\n"},
	} {
		require.Contains(t, edited, add[0])
		edited = strings.Replace(edited, add[0], add[0]+add[1], 1)
	}
	require.NoError(t, os.WriteFile(path, []byte(edited), 0o644))
}

// TestDailyMergesADayAgainAsLocalMode merges a day whose branches had no
// requests yet, adds a line by hand, then merges it again with the requests.
func TestDailyMergesADayAgainAsLocalMode(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	pairing := "    - Pairing with QA on the login flow\n"
	moved := func(p string) (string, error) {
		a, err := keepAll(p)
		web := "    - Fix the header colors\n"
		return strings.Replace(strings.Replace(a, pairing, "", 1), web, web+pairing, 1), err
	}
	for name, second := range map[string][]answer{
		"LLM answer":                {keepAll},
		"sub-bullet moved, retried": {moved, keepAll},
		"fallback":                  {failing},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			first := reportCase{format: "weekly-days", day: "2026-12-03", local: []string{"requests.input.jsonl"}, answers: []answer{dataOnly}}
			again := first
			again.changes, again.answers = "changes.input.json", second
			generated := "events/2026/12/03.generated.md"

			sum, _, settings := localMode(t, first)
			local := logRepo(t, first, settings, sum.Path)
			writeFile(t, local, sum.Path, sum.Doc)
			writeFile(t, local, generated, sum.Generated)
			addLine(t, local, sum.Path, "## Thursday - Dec_03")
			sum, fake, _ := localModeIn(t, again, local)

			remote := logRepo(t, first, settings, sum.Path)
			remoteMode(t, w, remote, first)
			addLine(t, remote, sum.Path, "## Thursday - Dec_03")
			writeFile(t, remote, "events/2026/12/03.changes.json", fixtures.N8nFile(t, again.changes))
			out, prompts := remoteMode(t, w, remote, again)

			assert.NotContains(t, string(sum.Section), "- **app** · app · in progress\n")
			assert.Contains(t, string(sum.Section), "\n- Called the bank about the sandbox\n")
			assert.Contains(t, string(sum.Section), "\n    - Add login form\n        - Waiting on the design review\n")
			assert.Contains(t, string(sum.Section), "\n"+headerReview+pairing)
			require.Len(t, prompts, len(fake.calls), "LLM calls")
			for i, call := range fake.calls {
				assert.Equal(t, call[1], prompts[i], "user prompt %d", i)
			}
			if len(second) > 1 {
				assert.Contains(t, prompts[1], `hand-written line not under "`+strings.TrimSuffix(headerReview, "\n")+`": "`+strings.TrimSuffix(pairing, "\n")+`"`)
			}
			assert.Equal(t, string(sum.Section), out["section"])
			got, err := os.ReadFile(filepath.Join(remote, filepath.FromSlash(sum.Path)))
			require.NoError(t, err)
			assert.Equal(t, string(sum.Doc), string(got))
			assert.Equal(t, generated, logrepo.GeneratedPath(time.Date(2026, 12, 3, 0, 0, 0, 0, jakarta)))
			got, err = os.ReadFile(filepath.Join(remote, filepath.FromSlash(generated)))
			require.NoError(t, err)
			assert.Equal(t, string(sum.Generated), string(got))
			assert.Equal(t, generated, out["generated"])
		})
	}
}

// TestDailyKeepsAHandWrittenLineUnderAnItemWhoseTimeGrew merges a day, adds
// a line under app's item by hand, then merges it again after a later push.
func TestDailyKeepsAHandWrittenLineUnderAnItemWhoseTimeGrew(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	first := reportCase{format: "weekly-days", day: "2026-12-04", local: []string{"checkouts.input.jsonl"}, answers: []answer{dataOnly}}
	again := first
	again.local, again.answers = []string{"checkouts.input.jsonl", "later.input.jsonl"}, []answer{failing}
	item, pairing := "- **app** · app · in progress · 09:30\n", "    - Pairing with QA\n"
	addPairing := func(dir, rel string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		b, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Contains(t, string(b), item)
		require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(b), item, item+pairing, 1)), 0o644))
	}
	generated := "events/2026/12/04.generated.md"

	sum, _, settings := localMode(t, first)
	local := logRepo(t, first, settings, sum.Path)
	writeFile(t, local, sum.Path, sum.Doc)
	writeFile(t, local, generated, sum.Generated)
	addPairing(local, sum.Path)
	sum, _, _ = localModeIn(t, again, local)

	remote := logRepo(t, first, settings, sum.Path)
	remoteMode(t, w, remote, first)
	addPairing(remote, sum.Path)
	l, _ := eventFiles(t, again)
	writeFile(t, remote, "events/2026/12/04.jsonl", l)
	out, _ := remoteMode(t, w, remote, again)

	assert.Equal(t, "## Friday - Dec_04\n\n**✅ Done**\n\n- **app** · app · in progress · 09:30–11:45\n    - Add the x\n"+pairing,
		string(sum.Section))
	assert.Equal(t, string(sum.Section), out["section"])
}

// TestCheckAnswerAcceptsTheLabelsOfThePlainList checks an answer whose
// headings and labels all come from the plain list, as Validate does.
func TestCheckAnswerAcceptsTheLabelsOfThePlainList(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	plain := "## Friday - Dec_04\n\n### Work\n\n- Review onboarding docs\n\n**Blockers**:\n\n- VPN down\n"
	nodes := withConfig(t.TempDir())
	nodes["Load day"] = []map[string]any{{
		"day": "2026-12-04", "path": "logs/report.md", "generated": "events/2026/12/04.generated.md",
		"doc": "# Week\n", "plain": plain, "old": nil, "user": "Data:\n\n" + plain,
	}}

	res := runCode(t, w, "Check answer", codeRun{Items: []map[string]any{llmReply(plain, nil)}, Nodes: nodes})

	require.Empty(t, report.Validate([]byte(plain), nil, []byte(plain)))
	require.Len(t, res.Out, 1)
	assert.Equal(t, false, res.Out[0]["retry"])
	assert.Equal(t, false, res.Out[0]["fallback"])
	assert.Equal(t, plain, res.Out[0]["section"])
}
